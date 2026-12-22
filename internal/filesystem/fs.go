package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/preemynence/macspace/internal/platform/darwin"
)

// DevIno uniquely identifies a filesystem inode on a given device.
type DevIno struct {
	Dev uint64
	Ino uint64
}

// HardLinkTracker deduplicates files with Nlink > 1 so allocated bytes are counted once.
type HardLinkTracker struct {
	mu   sync.Mutex
	seen map[DevIno]struct{}
}

// NewHardLinkTracker constructs an empty tracker.
func NewHardLinkTracker() *HardLinkTracker {
	return &HardLinkTracker{seen: make(map[DevIno]struct{})}
}

// MarkAndCheck returns true if this (dev, ino) was already seen.
// Only records entries with nlink > 1 to minimize memory usage.
func (h *HardLinkTracker) MarkAndCheck(dev, ino, nlink uint64) bool {
	if nlink <= 1 {
		return false
	}
	key := DevIno{Dev: dev, Ino: ino}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, exists := h.seen[key]; exists {
		return true
	}
	h.seen[key] = struct{}{}
	return false
}

// HasPathPrefix reports whether path equals root or resides strictly beneath root
// on a path-separator boundary (so /tmp/foo2 does NOT match /tmp/foo).
func HasPathPrefix(path, root string) bool {
	p := filepath.Clean(path)
	r := filepath.Clean(root)
	if p == r {
		return true
	}
	if r == string(os.PathSeparator) {
		return strings.HasPrefix(p, r)
	}
	return strings.HasPrefix(p, r+string(os.PathSeparator))
}

// ContainsTraversal detects relative ".." segments or NUL/control characters.
func ContainsTraversal(raw string) bool {
	if raw == "" || strings.ContainsRune(raw, 0) {
		return true
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	parts := strings.Split(raw, "/")
	for _, part := range parts {
		if part == ".." {
			return true
		}
	}
	return false
}

// VerifyNoSymlinkParents walks every path component from root to target using lstat
// and fails closed if any component is a symlink.
func VerifyNoSymlinkParents(path string) error {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("path must be absolute: %q", path)
	}
	cur := string(os.PathSeparator)
	parts := strings.Split(strings.TrimPrefix(clean, string(os.PathSeparator)), string(os.PathSeparator))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return fmt.Errorf("traversal segment rejected: %q", path)
		}
		cur = filepath.Join(cur, part)
		st, err := darwin.LstatFile(cur)
		if err != nil {
			return fmt.Errorf("lstat %q: %w", cur, err)
		}
		if st.IsSymlink {
			// On macOS, /var -> private/var and /tmp -> private/tmp are standard OS symlinks;
			// callers validating user-provided roots should resolve the root first.
			return fmt.Errorf("symlink component detected at %q", cur)
		}
	}
	return nil
}

// VerifyNoSymlinkBelowRoot verifies every component strictly below canonicalRoot
// up to and including target is NOT a symlink.
func VerifyNoSymlinkBelowRoot(canonicalRoot, target string) error {
	root := filepath.Clean(canonicalRoot)
	tgt := filepath.Clean(target)
	if !HasPathPrefix(tgt, root) {
		return fmt.Errorf("target %q outside root %q", tgt, root)
	}
	rel, err := filepath.Rel(root, tgt)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	cur := root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return fmt.Errorf("traversal rejected: %q", target)
		}
		cur = filepath.Join(cur, part)
		st, err := darwin.LstatFile(cur)
		if err != nil {
			return fmt.Errorf("lstat %q: %w", cur, err)
		}
		if st.IsSymlink {
			return fmt.Errorf("symlink detected beneath root at %q", cur)
		}
	}
	return nil
}

// CanonicalDir resolves symlinks for an existing directory and confirms it is a directory.
func CanonicalDir(path string) (string, uint64, error) {
	if ContainsTraversal(path) || !filepath.IsAbs(path) {
		return "", 0, fmt.Errorf("invalid root path: %q", path)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", 0, err
	}
	st, err := darwin.LstatFile(resolved)
	if err != nil {
		return "", 0, err
	}
	if !st.IsDir {
		return "", 0, fmt.Errorf("not a directory: %q", resolved)
	}
	return resolved, st.Dev, nil
}

// ExpandHome replaces a leading $HOME or ~ with the user's home directory.
func ExpandHome(p, home string) string {
	if p == "$HOME" || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "$HOME/") {
		return filepath.Join(home, strings.TrimPrefix(p, "$HOME/"))
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, strings.TrimPrefix(p, "~/"))
	}
	return p
}

// IsExcluded checks whether path matches any excluded directory prefix.
func IsExcluded(path string, excluded []string) bool {
	for _, ex := range excluded {
		if ex == "" {
			continue
		}
		if HasPathPrefix(path, ex) {
			return true
		}
	}
	return false
}

// DefaultScanExclusions returns pseudo/system mount points never traversed by default.
func DefaultScanExclusions() []string {
	return []string{
		"/dev",
		"/net",
		"/home",
		"/cores",
		"/System/Volumes/Preboot",
		"/System/Volumes/Recovery",
		"/System/Volumes/Update",
		"/System/Volumes/VM",
		"/System/Volumes/iSCPreboot",
	}
}

// IsCloudPath identifies well-known macOS cloud-synced directories.
func IsCloudPath(path, home string) bool {
	if home == "" {
		return false
	}
	cloudRoots := []string{
		filepath.Join(home, "Library", "Mobile Documents"),
		filepath.Join(home, "Library", "CloudStorage"),
	}
	for _, r := range cloudRoots {
		if HasPathPrefix(path, r) {
			return true
		}
	}
	return false
}
