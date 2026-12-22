package applications

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
)

// knownAppDirs maps bundle ID prefixes / names to known cache and support folder hints.
var knownAppHints = map[string]struct {
	Caches  []string
	Support []string
}{
	"com.google.chrome":         {Caches: []string{"Google/Chrome"}, Support: []string{"Google/Chrome"}},
	"com.apple.safari":          {Caches: []string{"com.apple.Safari"}, Support: []string{}},
	"org.mozilla.firefox":       {Caches: []string{"Firefox"}, Support: []string{"Firefox"}},
	"com.microsoft.edgemac":     {Caches: []string{"Microsoft Edge"}, Support: []string{"Microsoft Edge"}},
	"com.microsoft.teams2":      {Caches: []string{"com.microsoft.teams2"}, Support: []string{"Microsoft/Teams"}},
	"com.tinyspeck.slackmacgap": {Caches: []string{"com.tinyspeck.slackmacgap"}, Support: []string{"Slack"}},
	"com.hnc.discord":           {Caches: []string{"com.hnc.Discord"}, Support: []string{"discord"}},
	"com.spotify.client":        {Caches: []string{"com.spotify.client"}, Support: []string{"Spotify"}},
	"us.zoom.xos":               {Caches: []string{"us.zoom.xos"}, Support: []string{"zoom.us"}},
	"net.whatsapp.whatsapp":     {Caches: []string{"net.whatsapp.WhatsApp"}, Support: []string{"WhatsApp"}},
	"ru.keepcoder.telegram":     {Caches: []string{"ru.keepcoder.Telegram"}, Support: []string{"Telegram Desktop"}},
	"com.microsoft.vscode":      {Caches: []string{"com.microsoft.VSCode"}, Support: []string{"Code"}},
}

// Manager discovers installed macOS applications and their associated cache/support sizes.
type Manager struct {
	HomeDir string
}

// NewManager constructs an application manager.
func NewManager(homeDir string) *Manager {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return &Manager{HomeDir: homeDir}
}

// Discover scans /Applications and ~/Applications (read-only).
func (m *Manager) Discover(extraRoots ...string) []models.AppInfo {
	roots := []string{"/Applications"}
	if m.HomeDir != "" {
		roots = append(roots, filepath.Join(m.HomeDir, "Applications"))
	}
	roots = append(roots, extraRoots...)
	running := darwin.RunningBundleIDs()

	seen := map[string]bool{}
	var apps []models.AppInfo
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !strings.HasSuffix(ent.Name(), ".app") {
				continue
			}
			appPath := filepath.Join(root, ent.Name())
			if seen[appPath] {
				continue
			}
			st, err := darwin.LstatFile(appPath)
			if err != nil || !st.IsDir || st.IsSymlink {
				continue
			}
			seen[appPath] = true
			info := m.inspectBundle(appPath, ent.Name(), st.ModTimeUnixNano, running)
			apps = append(apps, info)
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		return apps[i].BundleSize > apps[j].BundleSize
	})
	return apps
}

func (m *Manager) inspectBundle(appPath, dirName string, modNano int64, running map[string]bool) models.AppInfo {
	name := strings.TrimSuffix(dirName, ".app")
	info := models.AppInfo{
		Name:       name,
		Path:       appPath,
		ModTime:    time.Unix(0, modNano),
		BundleSize: dirAllocatedSize(appPath, 8),
	}

	plistPath := filepath.Join(appPath, "Contents", "Info.plist")
	if xmlData, err := darwin.ReadPlistXML(plistPath); err == nil {
		kv := parsePlistDict(xmlData)
		if v := kv["CFBundleDisplayName"]; v != "" {
			info.Name = v
		} else if v := kv["CFBundleName"]; v != "" {
			info.Name = v
		}
		info.BundleID = kv["CFBundleIdentifier"]
		if v := kv["CFBundleShortVersionString"]; v != "" {
			info.Version = v
		} else {
			info.Version = kv["CFBundleVersion"]
		}
		if exe := kv["CFBundleExecutable"]; exe != "" {
			exePath := filepath.Join(appPath, "Contents", "MacOS", exe)
			info.Architecture = darwin.DetectBinaryArch(exePath)
		}
	}

	if info.BundleID != "" {
		info.IsRunning = running[strings.ToLower(info.BundleID)]
	}

	if m.HomeDir != "" && info.BundleID != "" {
		cachesBase := filepath.Join(m.HomeDir, "Library", "Caches")
		supportBase := filepath.Join(m.HomeDir, "Library", "Application Support")

		cacheCandidates := []string{filepath.Join(cachesBase, info.BundleID)}
		supportCandidates := []string{filepath.Join(supportBase, info.BundleID), filepath.Join(supportBase, info.Name)}

		if hint, ok := knownAppHints[strings.ToLower(info.BundleID)]; ok {
			for _, c := range hint.Caches {
				cacheCandidates = append(cacheCandidates, filepath.Join(cachesBase, c))
			}
			for _, s := range hint.Support {
				supportCandidates = append(supportCandidates, filepath.Join(supportBase, s))
			}
		}

		seenC := map[string]bool{}
		for _, p := range cacheCandidates {
			if seenC[p] {
				continue
			}
			if st, err := darwin.LstatFile(p); err == nil && st.IsDir && !st.IsSymlink {
				seenC[p] = true
				info.CachePaths = append(info.CachePaths, p)
				info.CacheSize += dirAllocatedSize(p, 8)
			}
		}

		seenS := map[string]bool{}
		for _, p := range supportCandidates {
			if seenS[p] {
				continue
			}
			if st, err := darwin.LstatFile(p); err == nil && st.IsDir && !st.IsSymlink {
				seenS[p] = true
				info.SupportPaths = append(info.SupportPaths, p)
				info.SupportSize += dirAllocatedSize(p, 6)
			}
		}
	}
	return info
}

func parsePlistDict(xmlData []byte) map[string]string {
	out := make(map[string]string)
	dec := xml.NewDecoder(strings.NewReader(string(xmlData)))
	var currentKey string
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "dict" {
				depth++
			} else if depth == 1 && t.Name.Local == "key" {
				var k string
				if dec.DecodeElement(&k, &t) == nil {
					currentKey = k
				}
			} else if depth == 1 && currentKey != "" && t.Name.Local == "string" {
				var v string
				if dec.DecodeElement(&v, &t) == nil {
					out[currentKey] = v
				}
				currentKey = ""
			} else if depth == 1 && currentKey != "" {
				currentKey = ""
			}
		case xml.EndElement:
			if t.Name.Local == "dict" {
				depth--
			}
		}
	}
	return out
}

func dirAllocatedSize(root string, maxDepth int) int64 {
	st, err := darwin.LstatFile(root)
	if err != nil || !st.IsDir {
		return 0
	}
	rootDev := st.Dev
	tracker := filesystem.NewHardLinkTracker()
	var total int64
	var walk func(p string, depth int)
	walk = func(p string, depth int) {
		if depth > maxDepth {
			return
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return
		}
		for _, ent := range entries {
			full := filepath.Join(p, ent.Name())
			fst, err := darwin.LstatFile(full)
			if err != nil || fst.IsSymlink || fst.Dev != rootDev || fst.IsCloudPlaceholder {
				continue
			}
			if fst.IsDir {
				walk(full, depth+1)
				continue
			}
			if fst.IsRegular && !tracker.MarkAndCheck(fst.Dev, fst.Ino, fst.Nlink) {
				total += fst.AllocatedSize
			}
		}
	}
	walk(root, 0)
	return total
}
