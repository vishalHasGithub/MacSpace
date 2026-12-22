package scanner

import (
	"container/heap"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/preemynence/macspace/internal/categorizer"
	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
)

const (
	maxLargeFiles     = 250
	maxTopDirs        = 50
	maxDirIndex       = 400
	maxCoverageIssues = 200
	progressInterval  = 150 * time.Millisecond
)

// ProgressFunc receives throttled scan progress snapshots.
type ProgressFunc func(models.ScanProgress)

// Scanner performs bounded-memory, read-only filesystem scans.
type Scanner struct {
	HomeDir  string
	Registry *categorizer.Registry
}

// New creates a Scanner scoped to the given home directory (defaults to os.UserHomeDir).
func New(homeDir string) *Scanner {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return &Scanner{HomeDir: homeDir, Registry: categorizer.DefaultRegistry()}
}

func (s *Scanner) activeRegistry() *categorizer.Registry {
	if s.Registry != nil {
		return s.Registry
	}
	return categorizer.DefaultRegistry()
}

// QuickRoots returns standard safe user-accessible storage locations for Quick Scan.
func (s *Scanner) QuickRoots() []string {
	candidates := []string{
		filepath.Join(s.HomeDir, "Downloads"),
		filepath.Join(s.HomeDir, "Desktop"),
		filepath.Join(s.HomeDir, "Documents"),
		filepath.Join(s.HomeDir, "Pictures"),
		filepath.Join(s.HomeDir, "Movies"),
		filepath.Join(s.HomeDir, "Music"),
		filepath.Join(s.HomeDir, "Library", "Caches"),
		filepath.Join(s.HomeDir, "Library", "Logs"),
		filepath.Join(s.HomeDir, "Library", "Application Support"),
		filepath.Join(s.HomeDir, "Library", "Developer"),
		filepath.Join(s.HomeDir, ".cache"),
		filepath.Join(s.HomeDir, ".gradle"),
		filepath.Join(s.HomeDir, ".npm"),
		"/Applications",
	}
	var roots []string
	for _, c := range candidates {
		if st, err := darwin.LstatFile(c); err == nil && st.IsDir {
			roots = append(roots, c)
		}
	}
	return roots
}

// DeepRoots returns the user home directory and /Applications (safe, non-system).
func (s *Scanner) DeepRoots() []string {
	var roots []string
	if st, err := darwin.LstatFile(s.HomeDir); err == nil && st.IsDir {
		roots = append(roots, s.HomeDir)
	}
	if st, err := darwin.LstatFile("/Applications"); err == nil && st.IsDir {
		roots = append(roots, "/Applications")
	}
	return roots
}

// Scan executes a read-only scan with context cancellation and throttled progress.
func (s *Scanner) Scan(ctx context.Context, opts models.ScanOptions, onProgress ProgressFunc) models.ScanSummary {
	started := time.Now()
	scanID := fmt.Sprintf("scan-%d", started.UnixNano())

	mode := opts.Mode
	if mode == "" {
		mode = models.ScanModeQuick
	}

	roots := opts.Roots
	if len(roots) == 0 {
		switch mode {
		case models.ScanModeDeep:
			roots = s.DeepRoots()
		default:
			roots = s.QuickRoots()
		}
	}

	// Deduplicate & canonicalize valid roots while recording their mount IDs.
	type rootTarget struct {
		path  string
		devID uint64
	}
	var targets []rootTarget
	seenRoots := map[string]bool{}
	excluded := append(filesystem.DefaultScanExclusions(), opts.ExcludedPaths...)
	var resolvedRoots []string

	var coverage models.ScanCoverage
	var covMu sync.Mutex
	addIssue := func(kind, path, reason string) {
		covMu.Lock()
		defer covMu.Unlock()
		switch kind {
		case "permission":
			coverage.PermissionErrors++
			if strings.Contains(path, "/Library/Mail") ||
				strings.Contains(path, "/Library/Messages") ||
				strings.Contains(path, "/.Trash") ||
				strings.Contains(path, "/Library/Safari") {
				coverage.NeedsFDAHint = true
			}
		case "symlink_skipped":
			coverage.SymlinksSkipped++
		case "cloud_placeholder":
			coverage.CloudPlaceholders++
		case "mount_boundary":
			coverage.MountSkips++
		case "io_error":
			coverage.IOErrors++
		}
		if len(coverage.Issues) < maxCoverageIssues {
			coverage.Issues = append(coverage.Issues, models.CoverageIssue{
				Path:   path,
				Reason: reason,
				Kind:   kind,
			})
		} else {
			coverage.TruncatedIssues++
		}
	}

	for _, raw := range roots {
		canon, devID, err := filesystem.CanonicalDir(raw)
		if err != nil {
			if darwin.IsPermissionError(err) {
				addIssue("permission", raw, err.Error())
			} else {
				addIssue("io_error", raw, err.Error())
			}
			continue
		}
		if seenRoots[canon] {
			continue
		}
		seenRoots[canon] = true
		targets = append(targets, rootTarget{path: canon, devID: devID})
		resolvedRoots = append(resolvedRoots, canon)
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 4
	}
	if concurrency > 8 {
		concurrency = 8
	}
	minLarge := opts.MinLargeFileBytes
	if minLarge <= 0 {
		minLarge = 100 * 1024 * 1024
	}
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 20
	}

	var filesScanned atomic.Int64
	var dirsScanned atomic.Int64
	var logicalBytes atomic.Int64
	var allocatedBytes atomic.Int64
	var hardLinksDeduped atomic.Int64
	var currentPath atomic.Value
	currentPath.Store("")

	tracker := filesystem.NewHardLinkTracker()

	var aggMu sync.Mutex
	catMap := make(map[models.Category]*models.CategorySummary)
	dirMap := make(map[string]*models.DirStat)
	largeHeap := &fileMinHeap{}
	heap.Init(largeHeap)
	var downloads []models.DownloadItem
	downloadsDir := ""
	if s.HomeDir != "" {
		if dCanon, _, err := filesystem.CanonicalDir(filepath.Join(s.HomeDir, "Downloads")); err == nil {
			downloadsDir = dCanon
		}
	}

	// Emit throttled progress in a companion goroutine.
	stopProg := make(chan struct{})
	var progWG sync.WaitGroup
	if onProgress != nil {
		progWG.Add(1)
		go func() {
			defer progWG.Done()
			ticker := time.NewTicker(progressInterval)
			defer ticker.Stop()
			for {
				select {
				case <-stopProg:
					return
				case <-ticker.C:
					cp, _ := currentPath.Load().(string)
					covMu.Lock()
					pe := coverage.PermissionErrors
					covMu.Unlock()
					onProgress(models.ScanProgress{
						ScanID:           scanID,
						Phase:            "Scanning storage",
						CurrentPath:      cp,
						FilesScanned:     filesScanned.Load(),
						DirsScanned:      dirsScanned.Load(),
						LogicalBytes:     logicalBytes.Load(),
						AllocatedBytes:   allocatedBytes.Load(),
						PermissionErrors: pe,
						ElapsedMs:        time.Since(started).Milliseconds(),
					})
				}
			}
		}()
	}

	type workItem struct {
		path      string
		root      string
		rootDevID uint64
		depth     int
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)

	var recordDirSize func(dirPath, root string, depth int, logical, alloc int64, isFile bool, hasErr bool)
	recordDirSize = func(dirPath, root string, depth int, logical, alloc int64, isFile bool, hasErr bool) {
		aggMu.Lock()
		defer aggMu.Unlock()
		cur := dirPath
		d := depth
		for {
			ds, ok := dirMap[cur]
			if !ok {
				// Bound directory index tracking to top 3 levels below each root.
				if d <= 3 {
					ds = &models.DirStat{
						Path:     cur,
						Name:     filepath.Base(cur),
						Category: s.activeRegistry().Classify(cur, s.HomeDir, false),
						Depth:    d,
					}
					dirMap[cur] = ds
				}
			}
			if ds != nil {
				ds.LogicalSize += logical
				ds.AllocatedSize += alloc
				if isFile {
					ds.FileCount++
				} else if cur == dirPath {
					ds.DirCount++
				}
				if hasErr {
					ds.HasErrors = true
				}
			}
			if cur == root {
				break
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
			d--
		}
	}

	var walkDir func(item workItem)
	walkDir = func(item workItem) {
		defer wg.Done()
		if ctx.Err() != nil {
			return
		}
		if item.depth > maxDepth {
			return
		}
		if filesystem.IsExcluded(item.path, excluded) {
			return
		}

		currentPath.Store(item.path)
		dirsScanned.Add(1)
		recordDirSize(item.path, item.root, item.depth, 0, 0, false, false)

		entries, err := os.ReadDir(item.path)
		if err != nil {
			if darwin.IsPermissionError(err) {
				addIssue("permission", item.path, "Permission denied (macOS privacy restriction or file permissions).")
			} else {
				addIssue("io_error", item.path, err.Error())
			}
			recordDirSize(item.path, item.root, item.depth, 0, 0, false, true)
			return
		}

		var subdirs []workItem
		for _, entry := range entries {
			if ctx.Err() != nil {
				return
			}
			full := filepath.Join(item.path, entry.Name())
			if filesystem.IsExcluded(full, excluded) {
				continue
			}

			st, err := darwin.LstatFile(full)
			if err != nil {
				if darwin.IsPermissionError(err) {
					addIssue("permission", full, "Permission denied.")
				} else {
					addIssue("io_error", full, err.Error())
				}
				continue
			}

			// Never follow symbolic links by default.
			if st.IsSymlink {
				addIssue("symlink_skipped", full, "Symbolic link not traversed for safety.")
				continue
			}

			// Do not cross mount boundaries unless explicitly allowed.
			if !opts.AllowExternalMount && st.Dev != item.rootDevID {
				addIssue("mount_boundary", full, "Skipped different volume/mount boundary.")
				continue
			}

			if st.IsDir {
				// Record top-level downloaded .app bundles as download items.
				if downloadsDir != "" && item.path == downloadsDir && strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
					ageDays := int(time.Since(time.Unix(0, st.ModTimeUnixNano)).Hours() / 24)
					aggMu.Lock()
					downloads = append(downloads, models.DownloadItem{
						Path:      full,
						Name:      entry.Name(),
						Kind:      "app_bundle",
						Extension: ".app",
						ModTime:   time.Unix(0, st.ModTimeUnixNano),
						AgeDays:   max(0, ageDays),
						Risk:      models.RiskReviewRequired,
						Identity:  st.ToIdentity(),
					})
					aggMu.Unlock()
				}
				subdirs = append(subdirs, workItem{
					path:      full,
					root:      item.root,
					rootDevID: item.rootDevID,
					depth:     item.depth + 1,
				})
				continue
			}

			if !st.IsRegular {
				continue
			}

			// Track cloud placeholders without opening them.
			if st.IsCloudPlaceholder {
				addIssue("cloud_placeholder", full, "Cloud placeholder (dataless); not opened or hashed.")
			}

			isDupHardLink := tracker.MarkAndCheck(st.Dev, st.Ino, st.Nlink)
			allocToCount := st.AllocatedSize
			if isDupHardLink {
				hardLinksDeduped.Add(1)
				allocToCount = 0
			}

			cat := s.activeRegistry().Classify(full, s.HomeDir, st.IsCloudPlaceholder)
			filesScanned.Add(1)
			logicalBytes.Add(st.LogicalSize)
			allocatedBytes.Add(allocToCount)
			recordDirSize(item.path, item.root, item.depth, st.LogicalSize, allocToCount, true, false)

			aggMu.Lock()
			cs, ok := catMap[cat]
			if !ok {
				cs = &models.CategorySummary{
					Category: cat,
					Label:    s.activeRegistry().LabelFor(cat),
				}
				catMap[cat] = cs
			}
			cs.LogicalSize += st.LogicalSize
			cs.AllocatedSize += allocToCount
			cs.FileCount++

			if st.AllocatedSize >= minLarge && !st.IsCloudPlaceholder && !isDupHardLink {
				fe := models.FileEntry{
					Path:               full,
					Name:               entry.Name(),
					ParentDir:          item.path,
					Extension:          strings.ToLower(filepath.Ext(entry.Name())),
					LogicalSize:        st.LogicalSize,
					AllocatedSize:      allocToCount,
					ModTime:            time.Unix(0, st.ModTimeUnixNano),
					Category:           cat,
					IsHidden:           strings.HasPrefix(entry.Name(), "."),
					IsCloudPlaceholder: st.IsCloudPlaceholder,
					IsSparse:           st.IsSparse,
					HardLinkCount:      st.Nlink,
					Identity:           st.ToIdentity(),
				}
				if largeHeap.Len() < maxLargeFiles {
					heap.Push(largeHeap, fe)
				} else if fe.AllocatedSize > (*largeHeap)[0].AllocatedSize {
					heap.Pop(largeHeap)
					heap.Push(largeHeap, fe)
				}
			}

			if downloadsDir != "" && item.path == downloadsDir && len(downloads) < 500 {
				ageDays := int(time.Since(time.Unix(0, st.ModTimeUnixNano)).Hours() / 24)
				downloads = append(downloads, models.DownloadItem{
					Path:          full,
					Name:          entry.Name(),
					Kind:          categorizer.ClassifyDownloadKind(entry.Name(), full, false),
					Extension:     strings.ToLower(filepath.Ext(entry.Name())),
					LogicalSize:   st.LogicalSize,
					AllocatedSize: allocToCount,
					ModTime:       time.Unix(0, st.ModTimeUnixNano),
					AgeDays:       max(0, ageDays),
					Risk:          models.RiskReviewRequired,
					Identity:      st.ToIdentity(),
				})
			}
			aggMu.Unlock()
		}

		// Spawn subdirs concurrently when semaphore slots are available; otherwise recurse inline to avoid deadlocks.
		for _, sd := range subdirs {
			if ctx.Err() != nil {
				return
			}
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func(sub workItem) {
					defer func() { <-sem }()
					walkDir(sub)
				}(sd)
			default:
				wg.Add(1)
				walkDir(sd)
			}
		}
	}

	for _, t := range targets {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		walkDir(workItem{path: t.path, root: t.path, rootDevID: t.devID, depth: 0})
	}
	wg.Wait()

	close(stopProg)
	progWG.Wait()

	cancelled := ctx.Err() != nil
	coverage.HardLinksDeduped = int(hardLinksDeduped.Load())
	if cancelled {
		coverage.Completeness = "partial"
	} else if coverage.PermissionErrors > 0 {
		if coverage.PermissionErrors >= 10 {
			coverage.Completeness = "limited"
		} else {
			coverage.Completeness = "partial"
		}
	} else {
		coverage.Completeness = "complete"
	}

	totalAlloc := allocatedBytes.Load()
	categories := make([]models.CategorySummary, 0, len(catMap))
	var reclaimEst int64
	for _, cs := range catMap {
		if totalAlloc > 0 {
			cs.SharePercent = float64(cs.AllocatedSize) / float64(totalAlloc) * 100
		}
		categories = append(categories, *cs)
		if cs.Category == models.CategoryAppCaches || cs.Category == models.CategoryLogs || cs.Category == models.CategoryTempFiles {
			reclaimEst += cs.AllocatedSize
		}
	}
	sort.Slice(categories, func(i, j int) bool {
		return categories[i].AllocatedSize > categories[j].AllocatedSize
	})

	allDirs := make([]models.DirStat, 0, len(dirMap))
	for _, ds := range dirMap {
		if ds.AllocatedSize > 0 || ds.LogicalSize > 0 || ds.HasErrors {
			allDirs = append(allDirs, *ds)
		}
	}
	sort.Slice(allDirs, func(i, j int) bool {
		return allDirs[i].AllocatedSize > allDirs[j].AllocatedSize
	})

	topDirs := allDirs
	if len(topDirs) > maxTopDirs {
		topDirs = topDirs[:maxTopDirs]
	}
	dirIdx := allDirs
	if len(dirIdx) > maxDirIndex {
		dirIdx = dirIdx[:maxDirIndex]
	}

	largeFiles := make([]models.FileEntry, largeHeap.Len())
	for i := len(largeFiles) - 1; i >= 0; i-- {
		largeFiles[i] = heap.Pop(largeHeap).(models.FileEntry)
	}

	sort.Slice(downloads, func(i, j int) bool {
		return downloads[i].AllocatedSize > downloads[j].AllocatedSize
	})

	// Flag likely duplicate downloads/installers sharing the same non-trivial size and kind.
	dlSizeCounts := make(map[string]int)
	for _, d := range downloads {
		if d.AllocatedSize > 0 && (d.Kind == "dmg" || d.Kind == "pkg" || d.Kind == "zip" || d.Kind == "tar" || d.Kind == "app_bundle") {
			key := fmt.Sprintf("%s:%d", d.Kind, d.AllocatedSize)
			dlSizeCounts[key]++
		}
	}
	for i := range downloads {
		key := fmt.Sprintf("%s:%d", downloads[i].Kind, downloads[i].AllocatedSize)
		if dlSizeCounts[key] > 1 {
			downloads[i].IsDuplicateGroup = true
		}
	}

	completed := time.Now()
	summary := models.ScanSummary{
		ScanID:          scanID,
		Mode:            mode,
		StartedAt:       started,
		CompletedAt:     completed,
		DurationMs:      completed.Sub(started).Milliseconds(),
		Roots:           resolvedRoots,
		TotalFiles:      filesScanned.Load(),
		TotalDirs:       dirsScanned.Load(),
		LogicalBytes:    logicalBytes.Load(),
		AllocatedBytes:  totalAlloc,
		ReclaimableEst:  reclaimEst,
		ReclaimableNote: "Estimate based on allocated bytes in recognized caches, logs, and temp locations. APFS clones, snapshots, and Trash retention may affect actual space freed.",
		Categories:      categories,
		TopDirectories:  topDirs,
		DirectoryIndex:  dirIdx,
		LargeFiles:      largeFiles,
		Downloads:       downloads,
		Coverage:        coverage,
		Cancelled:       cancelled,
	}

	if onProgress != nil {
		onProgress(models.ScanProgress{
			ScanID:           scanID,
			Phase:            "Scan complete",
			FilesScanned:     summary.TotalFiles,
			DirsScanned:      summary.TotalDirs,
			LogicalBytes:     summary.LogicalBytes,
			AllocatedBytes:   summary.AllocatedBytes,
			ReclaimableBytes: summary.ReclaimableEst,
			PermissionErrors: coverage.PermissionErrors,
			ElapsedMs:        summary.DurationMs,
			Done:             true,
			Cancelled:        cancelled,
		})
	}
	return summary
}

type fileMinHeap []models.FileEntry

func (h fileMinHeap) Len() int           { return len(h) }
func (h fileMinHeap) Less(i, j int) bool { return h[i].AllocatedSize < h[j].AllocatedSize }
func (h fileMinHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileMinHeap) Push(x any)        { *h = append(*h, x.(models.FileEntry)) }
func (h *fileMinHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}
