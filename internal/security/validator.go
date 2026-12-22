package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
)

// Validator is the centralized fail-closed gate for all cleanup and Finder operations.
type Validator struct {
	HomeDir string
	// AllowTempRoots is strictly for isolated automated tests (never enabled in production).
	AllowTempRoots []string
}

// NewValidator builds a production Validator anchored to homeDir.
func NewValidator(homeDir string) *Validator {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return &Validator{HomeDir: homeDir}
}

// ProtectedRoots returns absolute paths always blocked from generic/automated cleanup.
func (v *Validator) ProtectedRoots() []string {
	roots := []string{
		"/System",
		"/usr",
		"/bin",
		"/sbin",
		"/private",
		"/Library",
		"/cores",
		"/dev",
		"/net",
		"/home",
		"/System/Volumes/Preboot",
		"/System/Volumes/Recovery",
		"/System/Volumes/Update",
		"/System/Volumes/VM",
		"/System/Volumes/iSCPreboot",
	}
	if v.HomeDir != "" {
		roots = append(roots,
			filepath.Join(v.HomeDir, ".ssh"),
			filepath.Join(v.HomeDir, ".gnupg"),
			filepath.Join(v.HomeDir, ".aws"),
			filepath.Join(v.HomeDir, ".kube"),
			filepath.Join(v.HomeDir, ".netrc"),
			filepath.Join(v.HomeDir, ".git-credentials"),
			filepath.Join(v.HomeDir, ".config", "gh"),
			filepath.Join(v.HomeDir, ".docker", "config.json"),
			filepath.Join(v.HomeDir, "Library", "Keychains"),
			filepath.Join(v.HomeDir, "Library", "Mail"),
			filepath.Join(v.HomeDir, "Library", "Messages"),
			filepath.Join(v.HomeDir, "Library", "Contacts"),
			filepath.Join(v.HomeDir, "Library", "Calendars"),
			filepath.Join(v.HomeDir, "Library", "Mobile Documents"),
			filepath.Join(v.HomeDir, "Library", "CloudStorage"),
			filepath.Join(v.HomeDir, "Pictures", "Photos Library.photoslibrary"),
		)
	}
	return roots
}

// ProtectedExactDirs cannot be deleted directly or used as broad automated cleanup roots.
func (v *Validator) ProtectedExactDirs() []string {
	dirs := []string{"/", "/System/Volumes/Data", "/Applications", "/Volumes"}
	if v.HomeDir != "" {
		dirs = append(dirs,
			v.HomeDir,
			filepath.Join(v.HomeDir, "Library"),
			filepath.Join(v.HomeDir, "Library", "Application Support"),
			filepath.Join(v.HomeDir, "Library", "Caches"),
			filepath.Join(v.HomeDir, "Library", "Containers"),
			filepath.Join(v.HomeDir, "Library", "Group Containers"),
			filepath.Join(v.HomeDir, "Library", "Safari"),
			filepath.Join(v.HomeDir, "Documents"),
			filepath.Join(v.HomeDir, "Desktop"),
			filepath.Join(v.HomeDir, "Pictures"),
			filepath.Join(v.HomeDir, "Movies"),
			filepath.Join(v.HomeDir, "Music"),
			filepath.Join(v.HomeDir, "Downloads"),
			filepath.Join(v.HomeDir, ".Trash"),
		)
	}
	return dirs
}

// IsProtectedPath returns a reason if path violates protected-location rules.
// manualUserSelection permits removing an individual user-selected file inside
// personal dirs (e.g. Large Files / Duplicates / Downloads), while still blocking
// system paths, credentials, Mail/Messages/Photos, and cloud-managed stores.
func (v *Validator) IsProtectedPath(path string, manualUserSelection bool) (bool, string) {
	clean := filepath.Clean(path)
	lower := strings.ToLower(clean)

	// Block any path inside macOS volume roots directly or matching exact protected dirs.
	for _, ex := range v.ProtectedExactDirs() {
		if clean == filepath.Clean(ex) {
			return true, fmt.Sprintf("directory %q is protected and cannot be deleted directly", ex)
		}
	}

	// Never touch inside Photos libraries, Mail, Messages, Keychains, or credentials.
	if strings.Contains(lower, ".photoslibrary") {
		return true, "Photos Library contents are protected"
	}

	// Always check test temp roots first so automated tests work under /var/folders or /tmp.
	inTestRoot := false
	for _, tr := range v.AllowTempRoots {
		if resolved, err := filepath.EvalSymlinks(tr); err == nil {
			if filesystem.HasPathPrefix(clean, resolved) {
				inTestRoot = true
				break
			}
		}
		if filesystem.HasPathPrefix(clean, tr) {
			inTestRoot = true
			break
		}
	}

	if !inTestRoot {
		for _, pr := range v.ProtectedRoots() {
			pClean := filepath.Clean(pr)
			// Check exact/descendant match and ancestor match (cannot delete parent of protected dir).
			if filesystem.HasPathPrefix(clean, pClean) || filesystem.HasPathPrefix(pClean, clean) {
				return true, fmt.Sprintf("path overlaps protected location %q", pClean)
			}
		}
	}

	// Protect sensitive browser credential/profile artifacts even inside allowed dirs.
	base := filepath.Base(lower)
	switch base {
	case "login data", "login data-journal", "cookies", "cookies-journal",
		"bookmarks", "bookmarks.bak", "history", "history-journal",
		"web data", "preferences", "secure preferences", "key4.db",
		"logins.json", "places.sqlite", "cert9.db", "id_rsa", "id_ed25519",
		"authorized_keys", "known_hosts":
		return true, fmt.Sprintf("sensitive credential/profile file %q is protected", base)
	}

	// Block entire Application Support subdirectories from automated rules.
	if !manualUserSelection && v.HomeDir != "" {
		personalDirs := []string{
			filepath.Join(v.HomeDir, "Documents"),
			filepath.Join(v.HomeDir, "Desktop"),
			filepath.Join(v.HomeDir, "Pictures"),
			filepath.Join(v.HomeDir, "Movies"),
			filepath.Join(v.HomeDir, "Music"),
		}
		for _, pd := range personalDirs {
			if filesystem.HasPathPrefix(clean, pd) {
				return true, "personal documents are protected from automated cleanup"
			}
		}
	}

	return false, ""
}

// ValidateAllowedRoot ensures a rule's allowed_root is safe and never targets system or broad personal stores.
func (v *Validator) ValidateAllowedRoot(root string) (string, error) {
	if filesystem.ContainsTraversal(root) || !filepath.IsAbs(root) {
		return "", fmt.Errorf("invalid allowed root: %q", root)
	}
	clean := filepath.Clean(root)
	if blocked, reason := v.IsProtectedPath(clean, false); blocked {
		return "", fmt.Errorf("allowed root rejected: %s", reason)
	}
	return clean, nil
}

// ValidateCleanupCandidate performs the full fail-closed checklist immediately before cleanup.
func (v *Validator) ValidateCleanupCandidate(item models.CleanupCandidate) (string, error) {
	if item.ID == "" {
		return "", errors.New("missing candidate ID")
	}
	if item.Risk == models.RiskProtected {
		return "", errors.New("protected item cannot be deleted")
	}
	if item.Path == "" || item.AllowedRoot == "" {
		return "", errors.New("empty path or allowed root")
	}
	if filesystem.ContainsTraversal(item.Path) || filesystem.ContainsTraversal(item.AllowedRoot) {
		return "", errors.New("path traversal or control characters rejected")
	}
	if !filepath.IsAbs(item.Path) || !filepath.IsAbs(item.AllowedRoot) {
		return "", errors.New("paths must be absolute")
	}

	canonRoot, rootDev, err := filesystem.CanonicalDir(item.AllowedRoot)
	if err != nil {
		return "", fmt.Errorf("verify allowed root: %w", err)
	}

	cleanRoot := filepath.Clean(item.AllowedRoot)
	cleanTarget := filepath.Clean(item.Path)
	if !filesystem.HasPathPrefix(cleanTarget, cleanRoot) {
		// Also accept when caller already passed a canonicalized target path.
		if !filesystem.HasPathPrefix(cleanTarget, canonRoot) {
			return "", errors.New("target outside allowed root")
		}
		cleanRoot = canonRoot
	}
	rel, err := filepath.Rel(cleanRoot, cleanTarget)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", errors.New("refusing to delete entire allowed root or escaped path")
	}
	targetUnderCanonRoot := filepath.Join(canonRoot, rel)

	// Walk strictly below canonRoot checking for symlinks (rejects target symlink & parent symlinks).
	if err := filesystem.VerifyNoSymlinkBelowRoot(canonRoot, targetUnderCanonRoot); err != nil {
		return "", fmt.Errorf("symlink safety check failed: %w", err)
	}

	// Double-check canonical target resolves inside canonRoot.
	canonTarget, err := filepath.EvalSymlinks(targetUnderCanonRoot)
	if err != nil {
		return "", fmt.Errorf("canonicalize target: %w", err)
	}
	if !filesystem.HasPathPrefix(canonTarget, canonRoot) {
		return "", errors.New("canonical target escaped allowed root")
	}
	if canonTarget == canonRoot {
		return "", errors.New("refusing to delete entire allowed root directory")
	}

	manual := item.Source == "large_file" || item.Source == "duplicate" || item.Source == "download" || item.Source == "app_uninstall" || item.Source == "developer_tool"
	if blocked, reason := v.IsProtectedPath(canonTarget, manual); blocked {
		return "", errors.New(reason)
	}

	// Re-stat and check mount point + TOCTOU identity.
	st, err := darwin.LstatFile(canonTarget)
	if err != nil {
		return "", fmt.Errorf("re-stat target: %w", err)
	}
	if st.IsSymlink {
		return "", errors.New("target is a symbolic link")
	}
	if st.IsCloudPlaceholder {
		return "", errors.New("target is an evicted cloud placeholder")
	}
	if st.Dev != rootDev {
		return "", errors.New("target crosses mount boundary")
	}

	if item.Identity.Ino != 0 || item.Identity.Dev != 0 {
		if st.Dev != item.Identity.Dev || st.Ino != item.Identity.Ino {
			return "", errors.New("file identity changed since scan (TOCTOU protection)")
		}
		if st.IsDir != item.Identity.IsDir {
			return "", errors.New("file type changed since scan")
		}
		if !st.IsDir {
			if st.LogicalSize != item.Identity.Size || st.ModTimeUnixNano != item.Identity.ModTime {
				return "", errors.New("file size or modification time changed since scan")
			}
		}
	}

	return canonTarget, nil
}

// ValidatePlanMembership verifies the item belongs to the immutable plan and was not yet executed.
func ValidatePlanMembership(plan *models.CleanupPlan, itemID string) error {
	if plan == nil {
		return errors.New("missing cleanup plan")
	}
	if plan.ExecutedIDs != nil && plan.ExecutedIDs[itemID] {
		return errors.New("item already executed in this plan")
	}
	for _, it := range plan.Items {
		if it.ID == itemID {
			return nil
		}
	}
	return errors.New("item is not part of the approved cleanup plan")
}

// ValidateRevealPath validates a path before calling Finder reveal/open.
func (v *Validator) ValidateRevealPath(raw string) (string, error) {
	if raw == "" || !filepath.IsAbs(raw) || filesystem.ContainsTraversal(raw) {
		return "", errors.New("invalid path")
	}
	clean := filepath.Clean(raw)
	if _, err := darwin.LstatFile(clean); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", err
	}
	return resolved, nil
}
