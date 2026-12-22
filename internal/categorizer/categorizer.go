package categorizer

import (
	"path/filepath"
	"strings"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
)

// Classify assigns a storage Category using the built-in default Registry.
func Classify(path, home string, isCloudPlaceholder bool) models.Category {
	return defaultRegistry.Classify(path, home, isCloudPlaceholder)
}

// Classify assigns a storage Category using location, bundle context, metadata,
// and the merged default + user-configurable extension registry.
// Never uses extension alone to mark anything as safe to delete.
func (r *Registry) Classify(path, home string, isCloudPlaceholder bool) models.Category {
	if isCloudPlaceholder {
		return models.CategoryCloudManaged
	}
	clean := filepath.Clean(path)
	lower := strings.ToLower(clean)
	ext := strings.ToLower(filepath.Ext(clean))
	base := strings.ToLower(filepath.Base(clean))

	// 1. User-explicit extension overrides always win for non-cloud, non-Trash, non-system user files.
	if ext != "" && !isSafetyCriticalLocation(clean, home) {
		r.mu.RLock()
		customCat, isOverridden := r.overrides.ExtensionMap[ext]
		r.mu.RUnlock()
		if isOverridden && customCat != "" {
			return models.Category(customCat)
		}
	}

	// 2. High-precision location & macOS bundle rules.
	if home != "" {
		if filesystem.IsCloudPath(clean, home) {
			return models.CategoryCloudManaged
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, ".Trash")) {
			return models.CategoryTrash
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Mail")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Messages")) {
			return models.CategoryMailMessages
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Fonts")) {
			return models.CategoryFonts
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Audio")) {
			return models.CategoryAudio
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, ".ollama")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, ".lmstudio")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, ".cache", "huggingface")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, ".cache", "torch")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, ".cache", "whisper")) {
			return models.CategoryAIModels
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Caches")) {
			return models.CategoryAppCaches
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Logs")) {
			return models.CategoryLogs
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Containers")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Group Containers")) {
			// Virtual machine disks inside sandboxed containers (e.g. Docker Desktop Docker.raw, UTM).
			if strings.Contains(lower, "com.docker.docker") ||
				strings.Contains(lower, "com.utmapp.utm") ||
				strings.Contains(lower, "com.parallels.") ||
				strings.Contains(lower, "com.vmware.") {
				return models.CategoryVirtualMachines
			}
			return models.CategoryContainers
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Application Support")) {
			if strings.Contains(lower, "/mobilesync/backup") {
				return models.CategoryBackups
			}
			if strings.Contains(lower, "/adobe/common/media cache") ||
				strings.Contains(lower, "/adobe/common/peak files") ||
				strings.Contains(lower, "/code/cacheddata") ||
				strings.Contains(lower, "/code/cache/") ||
				strings.Contains(lower, "/slack/cache/") ||
				strings.Contains(lower, "/discord/cache/") ||
				strings.Contains(lower, "/spotify/persistentcache") {
				return models.CategoryAppCaches
			}
			if strings.Contains(lower, "/steam/") ||
				strings.Contains(lower, "/epic/") ||
				strings.Contains(lower, "/battle.net/") ||
				strings.Contains(lower, "/riot games/") ||
				strings.Contains(lower, "/minecraft/") ||
				strings.Contains(lower, "/gog.com/") ||
				strings.Contains(lower, "/blizzard/") {
				return models.CategoryGames
			}
			if strings.Contains(lower, "docker") || strings.Contains(lower, "utm") ||
				strings.Contains(lower, "parallels") || strings.Contains(lower, "virtualbox") ||
				strings.Contains(lower, "vmware") {
				return models.CategoryVirtualMachines
			}
			if strings.Contains(lower, "/application support/adobe/lightroom") {
				return models.CategoryImages
			}
			return models.CategoryAppSupport
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Games")) {
			return models.CategoryGames
		}
		if isDeveloperRoot(clean, home) {
			return models.CategoryDeveloperTools
		}
	}

	// Creative & managed library bundles anywhere on disk.
	if strings.Contains(lower, ".photoslibrary") || strings.Contains(lower, ".lrlibrary") ||
		strings.Contains(lower, ".lrdata") || strings.Contains(lower, ".captureone") {
		return models.CategoryImages
	}
	if strings.Contains(lower, ".fcpbundle") || strings.Contains(lower, ".imovielibrary") {
		return models.CategoryVideos
	}
	if strings.Contains(lower, ".logicx") || strings.Contains(lower, ".band/") || strings.HasSuffix(lower, ".band") {
		return models.CategoryAudio
	}
	if strings.Contains(lower, ".vmwarevm") || strings.Contains(lower, ".utm/") || strings.HasSuffix(lower, ".utm") ||
		strings.Contains(lower, ".pvm/") || strings.HasSuffix(lower, ".pvm") {
		return models.CategoryVirtualMachines
	}
	if strings.Contains(lower, "/node_modules/") || strings.Contains(lower, "/.git/objects/") ||
		strings.Contains(lower, "/.dart_tool/") || strings.Contains(lower, "/__pycache__/") ||
		strings.Contains(lower, "/deriveddata/") || strings.Contains(lower, "/.venv/") {
		return models.CategoryDeveloperTools
	}

	if filesystem.HasPathPrefix(clean, "/Library/Fonts") {
		return models.CategoryFonts
	}
	if filesystem.HasPathPrefix(clean, "/Library/Audio") || filesystem.HasPathPrefix(clean, "/Library/Application Support/Logic") ||
		filesystem.HasPathPrefix(clean, "/Library/Application Support/GarageBand") {
		return models.CategoryAudio
	}
	if filesystem.HasPathPrefix(clean, "/Applications") ||
		(home != "" && filesystem.HasPathPrefix(clean, filepath.Join(home, "Applications"))) ||
		strings.Contains(lower, ".app/") || strings.HasSuffix(lower, ".app") ||
		ext == ".prefpane" || ext == ".vst" || ext == ".vst3" || ext == ".component" || ext == ".saver" {
		return models.CategoryApplications
	}
	if filesystem.HasPathPrefix(clean, "/System") ||
		filesystem.HasPathPrefix(clean, "/usr") ||
		filesystem.HasPathPrefix(clean, "/bin") ||
		filesystem.HasPathPrefix(clean, "/sbin") ||
		filesystem.HasPathPrefix(clean, "/Library") {
		return models.CategorySystemFiles
	}
	if filesystem.HasPathPrefix(clean, "/tmp") ||
		filesystem.HasPathPrefix(clean, "/private/tmp") ||
		filesystem.HasPathPrefix(clean, "/var/tmp") ||
		filesystem.HasPathPrefix(clean, "/private/var/folders") {
		return models.CategoryTempFiles
	}
	if strings.Contains(lower, "/logs/") || ext == ".log" || ext == ".crash" || ext == ".ips" || ext == ".diag" {
		return models.CategoryLogs
	}
	if strings.Contains(lower, "/caches/") {
		return models.CategoryAppCaches
	}

	// 3. Configurable JSON extension lookup (defaults + user overrides).
	if cat, ok := r.LookupExtension(ext); ok {
		return cat
	}

	// Extensionless developer/config conventions
	if strings.Contains(lower, "/.config/") {
		return models.CategoryAppSupport
	}
	switch base {
	case "makefile", "dockerfile", "cmakelists.txt", "podfile", "gemfile", "rakefile", "gradlew", "license", "readme":
		return models.CategoryDeveloperTools
	}

	// 4. Fallback location buckets.
	if home != "" {
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Downloads")) {
			return models.CategoryDownloads
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Pictures")) {
			return models.CategoryImages
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Movies")) {
			return models.CategoryVideos
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Music")) {
			return models.CategoryAudio
		}
		if filesystem.HasPathPrefix(clean, filepath.Join(home, "Documents")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Desktop")) {
			return models.CategoryDocuments
		}
	}

	if strings.Contains(lower, "/library/") {
		return models.CategoryAppSupport
	}

	return models.CategoryUnknown
}

func isSafetyCriticalLocation(clean, home string) bool {
	if filesystem.HasPathPrefix(clean, "/System") ||
		filesystem.HasPathPrefix(clean, "/usr") ||
		filesystem.HasPathPrefix(clean, "/bin") ||
		filesystem.HasPathPrefix(clean, "/sbin") {
		return true
	}
	if home != "" {
		if filesystem.IsCloudPath(clean, home) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, ".Trash")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Mail")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Messages")) ||
			filesystem.HasPathPrefix(clean, filepath.Join(home, "Library", "Caches")) {
			return true
		}
	}
	return false
}

func isDeveloperRoot(clean, home string) bool {
	devRoots := []string{
		filepath.Join(home, "Library", "Developer"),
		filepath.Join(home, "Library", "Android"),
		filepath.Join(home, ".gradle"),
		filepath.Join(home, ".m2"),
		filepath.Join(home, ".npm"),
		filepath.Join(home, ".yarn"),
		filepath.Join(home, ".pnpm-store"),
		filepath.Join(home, ".cargo"),
		filepath.Join(home, ".rustup"),
		filepath.Join(home, ".pub-cache"),
		filepath.Join(home, ".nvm"),
		filepath.Join(home, ".pyenv"),
		filepath.Join(home, ".rbenv"),
		filepath.Join(home, ".conda"),
		filepath.Join(home, ".mamba"),
		filepath.Join(home, ".cache"),
		filepath.Join(home, "go", "pkg"),
	}
	for _, r := range devRoots {
		if filesystem.HasPathPrefix(clean, r) {
			return true
		}
	}
	return false
}

// ClassifyDownloadKind returns a display kind for items in ~/Downloads.
func ClassifyDownloadKind(name, path string, isDir bool) string {
	lower := strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(name))
	if isDir && strings.HasSuffix(lower, ".app") {
		return "app_bundle"
	}
	switch ext {
	case ".dmg":
		return "dmg"
	case ".pkg", ".mpkg":
		return "pkg"
	case ".zip":
		return "zip"
	case ".tar", ".gz", ".tgz", ".bz2", ".xz", ".zst", ".7z", ".rar":
		return "tar"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".md", ".csv", ".epub", ".mobi":
		return "document"
	case ".jpg", ".jpeg", ".png", ".heic", ".webp", ".raw", ".cr2", ".cr3", ".nef", ".arw", ".dng",
		".mp4", ".mov", ".mkv", ".mp3", ".m4a", ".wav", ".flac":
		return "media"
	default:
		return "other"
	}
}
