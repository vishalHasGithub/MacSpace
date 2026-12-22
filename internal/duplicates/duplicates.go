package duplicates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
)

const (
	partialChunkSize = 32 * 1024 // 32 KB head + 32 KB tail
	streamBufSize    = 512 * 1024
)

// Options configures a duplicate detection run.
type Options struct {
	Roots         []string
	MinSizeBytes  int64
	ExcludedPaths []string
}

// Finder performs staged exact duplicate detection without touching cloud placeholders or hard links.
type Finder struct {
	HomeDir string
}

// New creates a duplicate Finder.
func New(homeDir string) *Finder {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return &Finder{HomeDir: homeDir}
}

// Find runs the 4-stage pipeline:
// 1. Group by logical size
// 2. Partial head+tail SHA-256 hash
// 3. Full streaming SHA-256 hash
// 4. Byte-for-byte confirmation against group anchor
func (f *Finder) Find(ctx context.Context, opts Options) models.DuplicateScanResult {
	started := time.Now()
	res := models.DuplicateScanResult{
		ScanID:       fmt.Sprintf("dup-%d", started.UnixNano()),
		Roots:        opts.Roots,
		MinSizeBytes: opts.MinSizeBytes,
	}
	if res.MinSizeBytes <= 0 {
		res.MinSizeBytes = 1024 * 1024 // 1 MB default
	}

	excluded := append(filesystem.DefaultScanExclusions(), opts.ExcludedPaths...)
	// Never scan inside managed stores for duplicates.
	if f.HomeDir != "" {
		excluded = append(excluded,
			filepath.Join(f.HomeDir, "Library", "Mail"),
			filepath.Join(f.HomeDir, "Library", "Messages"),
			filepath.Join(f.HomeDir, "Library", "Mobile Documents"),
			filepath.Join(f.HomeDir, "Library", "CloudStorage"),
			filepath.Join(f.HomeDir, "Pictures", "Photos Library.photoslibrary"),
		)
	}

	bySize := make(map[int64][]models.DuplicateFile)
	tracker := filesystem.NewHardLinkTracker()

	for _, rawRoot := range opts.Roots {
		if ctx.Err() != nil {
			res.Cancelled = true
			break
		}
		canonRoot, rootDev, err := filesystem.CanonicalDir(rawRoot)
		if err != nil {
			if darwin.IsPermissionError(err) {
				res.PermissionErrors++
			}
			continue
		}

		var walk func(dir string)
		walk = func(dir string) {
			if ctx.Err() != nil || filesystem.IsExcluded(dir, excluded) {
				return
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				if darwin.IsPermissionError(err) {
					res.PermissionErrors++
				}
				return
			}
			for _, ent := range entries {
				if ctx.Err() != nil {
					return
				}
				full := filepath.Join(dir, ent.Name())
				if filesystem.IsExcluded(full, excluded) {
					continue
				}
				// Skip Photos library bundles anywhere.
				if filepath.Ext(ent.Name()) == ".photoslibrary" {
					continue
				}
				st, err := darwin.LstatFile(full)
				if err != nil {
					if darwin.IsPermissionError(err) {
						res.PermissionErrors++
					}
					continue
				}
				if st.IsSymlink || st.Dev != rootDev {
					continue
				}
				if st.IsDir {
					walk(full)
					continue
				}
				if !st.IsRegular || st.LogicalSize < res.MinSizeBytes {
					continue
				}
				if st.IsCloudPlaceholder {
					res.CloudSkipped++
					continue
				}
				// Hard links share an inode and are NOT independent reclaimable duplicates.
				if tracker.MarkAndCheck(st.Dev, st.Ino, st.Nlink) {
					res.HardLinksSkipped++
					continue
				}
				bySize[st.LogicalSize] = append(bySize[st.LogicalSize], models.DuplicateFile{
					Path:          full,
					Name:          ent.Name(),
					ParentDir:     dir,
					LogicalSize:   st.LogicalSize,
					AllocatedSize: st.AllocatedSize,
					ModTime:       time.Unix(0, st.ModTimeUnixNano),
					Identity:      st.ToIdentity(),
				})
			}
		}
		walk(canonRoot)
	}

	// Stage 2: Partial hash for size-collision groups.
	var groups []models.DuplicateGroup
	groupIdx := 0
	for size, files := range bySize {
		if ctx.Err() != nil {
			res.Cancelled = true
			break
		}
		if len(files) < 2 {
			continue
		}
		byPartial := make(map[string][]models.DuplicateFile)
		for _, df := range files {
			if ctx.Err() != nil {
				res.Cancelled = true
				break
			}
			ph, err := partialHash(df.Path, size)
			if err != nil {
				continue
			}
			byPartial[ph] = append(byPartial[ph], df)
		}

		// Stage 3: Full SHA-256 hash.
		for _, pFiles := range byPartial {
			if len(pFiles) < 2 || ctx.Err() != nil {
				continue
			}
			byFull := make(map[string][]models.DuplicateFile)
			for _, df := range pFiles {
				if ctx.Err() != nil {
					res.Cancelled = true
					break
				}
				fh, err := fullSHA256(ctx, df.Path)
				if err != nil {
					continue
				}
				byFull[fh] = append(byFull[fh], df)
			}

			// Stage 4: Byte-for-byte confirmation.
			for shaHex, candFiles := range byFull {
				if len(candFiles) < 2 || ctx.Err() != nil {
					continue
				}
				verified := verifyIdentical(ctx, candFiles)
				for _, cluster := range verified {
					if len(cluster) < 2 {
						continue
					}
					sort.Slice(cluster, func(i, j int) bool {
						return cluster[i].ModTime.Before(cluster[j].ModTime)
					})
					groupIdx++
					var reclaim int64
					for i := 1; i < len(cluster); i++ {
						reclaim += cluster[i].AllocatedSize
					}
					groups = append(groups, models.DuplicateGroup{
						GroupID:        fmt.Sprintf("dupgrp-%d", groupIdx),
						SHA256:         shaHex,
						LogicalSize:    size,
						AllocatedSize:  cluster[0].AllocatedSize,
						ReclaimableEst: reclaim,
						Files:          cluster,
					})
					res.TotalDuplicates += len(cluster) - 1
					res.ReclaimableEst += reclaim
				}
			}
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].ReclaimableEst > groups[j].ReclaimableEst
	})
	res.Groups = groups
	res.DurationMs = time.Since(started).Milliseconds()
	if ctx.Err() != nil {
		res.Cancelled = true
	}
	return res
}

func partialHash(path string, size int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	head := make([]byte, min(int64(partialChunkSize), size))
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	h.Write(head[:n])

	if size > int64(partialChunkSize)*2 {
		if _, err := f.Seek(size-int64(partialChunkSize), io.SeekStart); err == nil {
			tail := make([]byte, partialChunkSize)
			nt, err := io.ReadFull(f, tail)
			if err == nil || err == io.EOF || err == io.ErrUnexpectedEOF {
				h.Write(tail[:nt])
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fullSHA256(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	buf := make([]byte, streamBufSize)
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyIdentical(ctx context.Context, files []models.DuplicateFile) [][]models.DuplicateFile {
	var clusters [][]models.DuplicateFile
	for _, f := range files {
		if ctx.Err() != nil {
			return clusters
		}
		matched := false
		for i := range clusters {
			ok, err := filesEqual(ctx, clusters[i][0].Path, f.Path)
			if err == nil && ok {
				clusters[i] = append(clusters[i], f)
				matched = true
				break
			}
		}
		if !matched {
			clusters = append(clusters, []models.DuplicateFile{f})
		}
	}
	return clusters
}

func filesEqual(ctx context.Context, a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()

	ba := make([]byte, streamBufSize)
	bb := make([]byte, streamBufSize)
	for {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		na, ea := fa.Read(ba)
		nb, eb := fb.Read(bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if ea == io.EOF && eb == io.EOF {
			return true, nil
		}
		if ea != nil && ea != io.EOF {
			return false, ea
		}
		if eb != nil && eb != io.EOF {
			return false, eb
		}
	}
}
