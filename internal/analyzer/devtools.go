package analyzer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
)

var (
	ndkVersionRe = regexp.MustCompile(`ndkVersion\s*[=:]\s*["']?([0-9]+\.[0-9]+\.[0-9]+)["']?`)
	compileSDKRe = regexp.MustCompile(`compileSdk(?:Version)?\s*[=:]\s*([0-9]+)`)
	flutterNDKRe = regexp.MustCompile(`ndkVersion\s*=\s*["']?([0-9]+\.[0-9]+\.[0-9]+)["']?`)
)

// DevToolsAnalyzer detects installed developer ecosystems safely (read-only).
type DevToolsAnalyzer struct {
	HomeDir string
}

// NewDevToolsAnalyzer constructs a developer tools analyzer.
func NewDevToolsAnalyzer(homeDir string) *DevToolsAnalyzer {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return &DevToolsAnalyzer{HomeDir: homeDir}
}

// Detect inspects common developer toolchains and returns detected entries.
func (d *DevToolsAnalyzer) Detect(projectDirs []string) ([]models.DevToolInfo, []models.AndroidProjectRef) {
	var tools []models.DevToolInfo
	projects := d.AnalyzeAndroidProjects(projectDirs)
	usedNDKs := map[string][]string{}
	for _, p := range projects {
		for _, v := range p.NDKVersions {
			usedNDKs[v] = append(usedNDKs[v], filepath.Base(p.ProjectPath))
		}
	}

	// Android SDK
	androidRoot := firstExistingDir(
		os.Getenv("ANDROID_SDK_ROOT"),
		os.Getenv("ANDROID_HOME"),
		filepath.Join(d.HomeDir, "Library", "Android", "sdk"),
	)
	if androidRoot != "" {
		tool := models.DevToolInfo{
			ID:       "android_sdk",
			Name:     "Android SDK & NDK",
			Detected: true,
			RootPath: androidRoot,
			Notes:    "Prefer official sdkmanager commands for removal. Components required by detected projects are protected.",
		}
		for _, sub := range []struct {
			dir  string
			kind string
			risk models.RiskLevel
		}{
			{"ndk", "ndk", models.RiskReviewRequired},
			{"system-images", "emulator", models.RiskReviewRequired},
			{"build-tools", "sdk", models.RiskReviewRequired},
			{"platforms", "sdk", models.RiskReviewRequired},
			{"cmake", "sdk", models.RiskReviewRequired},
		} {
			p := filepath.Join(androidRoot, sub.dir)
			if ents, err := os.ReadDir(p); err == nil {
				for _, ent := range ents {
					if !ent.IsDir() {
						continue
					}
					cp := filepath.Join(p, ent.Name())
					sz := safeDirSize(cp, 8)
					inUse := false
					var usedBy []string
					if sub.kind == "ndk" {
						if u, ok := usedNDKs[ent.Name()]; ok {
							inUse = true
							usedBy = u
						}
					}
					risk := sub.risk
					note := "Review before removing. Use sdkmanager to uninstall safely."
					if inUse {
						risk = models.RiskProtected
						note = "Required by detected project(s): " + strings.Join(usedBy, ", ")
					}
					tool.TotalBytes += sz
					tool.Components = append(tool.Components, models.DevComponent{
						ID:         "android-" + sub.dir + "-" + ent.Name(),
						Name:       sub.dir + " / " + ent.Name(),
						Kind:       sub.kind,
						Path:       cp,
						SizeBytes:  sz,
						Risk:       risk,
						InUse:      inUse,
						UsedBy:     usedBy,
						Note:       note,
						ActionHint: "sdkmanager --uninstall \"" + sub.dir + ";" + ent.Name() + "\"",
					})
				}
			}
		}
		avdDir := filepath.Join(d.HomeDir, ".android", "avd")
		if ents, err := os.ReadDir(avdDir); err == nil {
			for _, ent := range ents {
				if !strings.HasSuffix(ent.Name(), ".avd") {
					continue
				}
				cp := filepath.Join(avdDir, ent.Name())
				sz := safeDirSize(cp, 6)
				tool.TotalBytes += sz
				tool.Components = append(tool.Components, models.DevComponent{
					ID:        "avd-" + ent.Name(),
					Name:      "Emulator: " + strings.TrimSuffix(ent.Name(), ".avd"),
					Kind:      "emulator",
					Path:      cp,
					SizeBytes: sz,
					Risk:      models.RiskReviewRequired,
					Note:      "Android Virtual Device disk image.",
				})
			}
		}
		tools = append(tools, tool)
	}

	// Xcode
	xcodeRoot := filepath.Join(d.HomeDir, "Library", "Developer", "Xcode")
	if isDir(xcodeRoot) {
		tool := models.DevToolInfo{
			ID:       "xcode",
			Name:     "Xcode",
			Detected: true,
			RootPath: xcodeRoot,
			Notes:    "DerivedData is safely regenerable. Archives and Device Support should be reviewed manually.",
		}
		for _, sub := range []struct {
			name string
			path string
			kind string
			risk models.RiskLevel
			note string
		}{
			{"DerivedData", filepath.Join(xcodeRoot, "DerivedData"), "cache", models.RiskLow, "Regenerated automatically on next build."},
			{"Archives", filepath.Join(xcodeRoot, "Archives"), "archive", models.RiskReviewRequired, "Signed app archives and dSYMs; keep needed release symbols."},
			{"iOS DeviceSupport", filepath.Join(xcodeRoot, "iOS DeviceSupport"), "sdk", models.RiskReviewRequired, "Debugging symbols for connected iOS versions."},
			{"CoreSimulator Devices", filepath.Join(d.HomeDir, "Library", "Developer", "CoreSimulator", "Devices"), "simulator", models.RiskReviewRequired, "Use `xcrun simctl delete unavailable` to remove obsolete simulators."},
		} {
			if isDir(sub.path) {
				sz := safeDirSize(sub.path, 8)
				tool.TotalBytes += sz
				tool.Components = append(tool.Components, models.DevComponent{
					ID:        "xcode-" + strings.ToLower(strings.ReplaceAll(sub.name, " ", "-")),
					Name:      sub.name,
					Kind:      sub.kind,
					Path:      sub.path,
					SizeBytes: sz,
					Risk:      sub.risk,
					Note:      sub.note,
				})
			}
		}
		tools = append(tools, tool)
	}

	// Package manager / toolchain caches
	simpleTools := []struct {
		id    string
		name  string
		path  string
		kind  string
		risk  models.RiskLevel
		notes string
	}{
		{"flutter", "Flutter / Dart Pub Cache", filepath.Join(d.HomeDir, ".pub-cache"), "cache", models.RiskReviewRequired, "Downloaded Dart/Flutter packages. Re-downloaded via `flutter pub get`."},
		{"gradle", "Gradle Caches", filepath.Join(d.HomeDir, ".gradle", "caches"), "cache", models.RiskReviewRequired, "Downloaded Gradle dependencies. Configuration files under ~/.gradle are excluded."},
		{"maven", "Maven Repository", filepath.Join(d.HomeDir, ".m2", "repository"), "cache", models.RiskReviewRequired, "Downloaded Maven artifacts. settings.xml is untouched."},
		{"go", "Go Module Cache", filepath.Join(d.HomeDir, "go", "pkg", "mod"), "cache", models.RiskReviewRequired, "Downloaded Go modules. Clean safely with `go clean -modcache`."},
		{"npm", "npm Cache", filepath.Join(d.HomeDir, ".npm"), "cache", models.RiskLow, "npm download cache."},
		{"yarn", "Yarn Cache", filepath.Join(d.HomeDir, "Library", "Caches", "Yarn"), "cache", models.RiskLow, "Yarn package cache."},
		{"pnpm", "pnpm Store", filepath.Join(d.HomeDir, ".pnpm-store"), "cache", models.RiskReviewRequired, "Content-addressable pnpm package store."},
		{"pip", "Python pip Cache", filepath.Join(d.HomeDir, "Library", "Caches", "pip"), "cache", models.RiskLow, "Downloaded Python wheel cache."},
		{"homebrew", "Homebrew Cache", filepath.Join(d.HomeDir, "Library", "Caches", "Homebrew"), "cache", models.RiskLow, "Cached bottle downloads. Clean via `brew cleanup`."},
		{"docker", "Docker Data", filepath.Join(d.HomeDir, "Library", "Containers", "com.docker.docker"), "volume", models.RiskProtected, "Contains Docker images, containers, and persistent volumes. Never remove volumes automatically."},
		{"ollama", "Ollama Models", filepath.Join(d.HomeDir, ".ollama", "models"), "model", models.RiskReviewRequired, "Local LLM weights. Explicit approval required before removing any model."},
		{"jetbrains", "JetBrains IDE Caches", filepath.Join(d.HomeDir, "Library", "Caches", "JetBrains"), "cache", models.RiskLow, "IDE indexes and caches; regenerated on next IDE launch."},
		{"vscode", "VS Code Cached Data", filepath.Join(d.HomeDir, "Library", "Application Support", "Code", "CachedData"), "cache", models.RiskLow, "Editor bytecode cache only; settings and extensions are untouched."},
	}
	for _, st := range simpleTools {
		if !isDir(st.path) {
			continue
		}
		sz := safeDirSize(st.path, 8)
		tools = append(tools, models.DevToolInfo{
			ID:         st.id,
			Name:       st.name,
			Detected:   true,
			RootPath:   st.path,
			TotalBytes: sz,
			Notes:      st.notes,
			Components: []models.DevComponent{
				{
					ID:        st.id + "-main",
					Name:      st.name,
					Kind:      st.kind,
					Path:      st.path,
					SizeBytes: sz,
					Risk:      st.risk,
					Note:      st.notes,
				},
			},
		})
	}

	return tools, projects
}

// AnalyzeAndroidProjects inspects Android & Flutter project directories for NDK/SDK dependencies.
func (d *DevToolsAnalyzer) AnalyzeAndroidProjects(projectDirs []string) []models.AndroidProjectRef {
	var refs []models.AndroidProjectRef
	flutterNDK := resolveFlutterSDKNDKVersion()

	for _, root := range projectDirs {
		if !isDir(root) {
			continue
		}
		_ = filepath.WalkDir(root, func(path string, de os.DirEntry, err error) error {
			if err != nil || !de.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if strings.Count(rel, string(os.PathSeparator)) > 4 {
				return filepath.SkipDir
			}
			name := de.Name()
			if name == "node_modules" || name == ".git" || name == "build" || name == ".dart_tool" || name == "Pods" {
				return filepath.SkipDir
			}
			isFlutter := fileExists(filepath.Join(path, "pubspec.yaml")) && isDir(filepath.Join(path, "android"))
			gradleBuild := firstExistingFile(
				filepath.Join(path, "android", "app", "build.gradle"),
				filepath.Join(path, "android", "app", "build.gradle.kts"),
				filepath.Join(path, "app", "build.gradle"),
				filepath.Join(path, "app", "build.gradle.kts"),
			)
			if !isFlutter && gradleBuild == "" {
				return nil
			}
			ref := models.AndroidProjectRef{
				ProjectPath:      path,
				ProjectType:      "android",
				ResolutionStatus: "unresolved",
			}
			if isFlutter {
				ref.ProjectType = "flutter"
			}
			if gradleBuild != "" {
				if data, err := os.ReadFile(gradleBuild); err == nil {
					content := string(data)
					for _, m := range ndkVersionRe.FindAllStringSubmatch(content, -1) {
						if len(m) > 1 {
							ref.NDKVersions = appendUnique(ref.NDKVersions, m[1])
						}
					}
					if strings.Contains(content, "flutter.ndkVersion") {
						if flutterNDK != "" {
							ref.NDKVersions = appendUnique(ref.NDKVersions, flutterNDK)
							ref.Details = fmt.Sprintf("Resolved flutter.ndkVersion to %s from Flutter SDK.", flutterNDK)
						} else {
							ref.Details = "Project references flutter.ndkVersion, but local Flutter SDK version could not be resolved."
						}
					}
					if m := compileSDKRe.FindStringSubmatch(content); len(m) > 1 {
						ref.CompileSDK = m[1]
					}
				}
			}
			if len(ref.NDKVersions) > 0 {
				if strings.Contains(ref.Details, "could not be resolved") {
					ref.ResolutionStatus = "mixed"
				} else {
					ref.ResolutionStatus = "confirmed"
				}
			}
			refs = append(refs, ref)
			return filepath.SkipDir
		})
	}
	return refs
}

func resolveFlutterSDKNDKVersion() string {
	flutterBin, err := exec.LookPath("flutter")
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(flutterBin)
	if err != nil {
		resolved = flutterBin
	}
	sdkRoot := filepath.Dir(filepath.Dir(resolved))
	gradleExt := filepath.Join(sdkRoot, "packages", "flutter_tools", "gradle", "src", "main", "groovy", "flutter.groovy")
	if !fileExists(gradleExt) {
		gradleExt = filepath.Join(sdkRoot, "packages", "flutter_tools", "gradle", "src", "main", "kotlin", "FlutterExtension.kt")
	}
	data, err := os.ReadFile(gradleExt)
	if err != nil {
		return ""
	}
	if m := flutterNDKRe.FindStringSubmatch(string(data)); len(m) > 1 {
		return m[1]
	}
	return ""
}

// InspectTrash reads top-level items inside ~/.Trash without modifying anything.
func InspectTrash(homeDir string) models.TrashInfo {
	trashPath := filepath.Join(homeDir, ".Trash")
	info := models.TrashInfo{Path: trashPath}
	entries, err := os.ReadDir(trashPath)
	if err != nil {
		if darwin.IsPermissionError(err) {
			info.AccessNote = "macOS privacy controls restrict reading ~/.Trash without Full Disk Access."
		} else {
			info.AccessNote = err.Error()
		}
		return info
	}
	info.Accessible = true
	for _, ent := range entries {
		full := filepath.Join(trashPath, ent.Name())
		st, err := darwin.LstatFile(full)
		if err != nil {
			continue
		}
		sz := st.AllocatedSize
		logical := st.LogicalSize
		if st.IsDir && !st.IsSymlink {
			sz = safeDirSize(full, 6)
			logical = sz
		}
		info.ItemCount++
		info.TotalBytes += sz
		if len(info.Items) < 200 {
			info.Items = append(info.Items, models.FileEntry{
				Path:          full,
				Name:          ent.Name(),
				ParentDir:     trashPath,
				Extension:     strings.ToLower(filepath.Ext(ent.Name())),
				LogicalSize:   logical,
				AllocatedSize: sz,
				ModTime:       time.Unix(0, st.ModTimeUnixNano),
				Category:      models.CategoryTrash,
				IsHidden:      strings.HasPrefix(ent.Name(), "."),
				Identity:      st.ToIdentity(),
			})
		}
	}
	return info
}

func safeDirSize(root string, maxDepth int) int64 {
	st, err := darwin.LstatFile(root)
	if err != nil || !st.IsDir || st.IsSymlink {
		return 0
	}
	dev := st.Dev
	tracker := filesystem.NewHardLinkTracker()
	var total int64
	var walk func(p string, depth int)
	walk = func(p string, depth int) {
		if depth > maxDepth {
			return
		}
		ents, err := os.ReadDir(p)
		if err != nil {
			return
		}
		for _, ent := range ents {
			full := filepath.Join(p, ent.Name())
			fst, err := darwin.LstatFile(full)
			if err != nil || fst.IsSymlink || fst.Dev != dev || fst.IsCloudPlaceholder {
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

func isDir(p string) bool {
	if p == "" {
		return false
	}
	st, err := darwin.LstatFile(p)
	return err == nil && st.IsDir && !st.IsSymlink
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func firstExistingDir(paths ...string) string {
	for _, p := range paths {
		if isDir(p) {
			return p
		}
	}
	return ""
}

func firstExistingFile(paths ...string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func appendUnique(slice []string, v string) []string {
	for _, s := range slice {
		if s == v {
			return slice
		}
	}
	return append(slice, v)
}
