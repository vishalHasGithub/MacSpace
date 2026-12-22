package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasPathPrefix(t *testing.T) {
	cases := []struct {
		path, root string
		want       bool
	}{
		{"/tmp/allowed/file.txt", "/tmp/allowed", true},
		{"/tmp/allowed", "/tmp/allowed", true},
		{"/tmp/allowed2/file.txt", "/tmp/allowed", false},
		{"/tmp/allow", "/tmp/allowed", false},
		{"/Users/a/b", "/", true},
	}
	for _, tc := range cases {
		if got := HasPathPrefix(tc.path, tc.root); got != tc.want {
			t.Errorf("HasPathPrefix(%q, %q) = %v, want %v", tc.path, tc.root, got, tc.want)
		}
	}
}

func TestContainsTraversal(t *testing.T) {
	for _, bad := range []string{"", "/a/../b", "../secret", "a\x00b", "a\nb"} {
		if !ContainsTraversal(bad) {
			t.Errorf("expected ContainsTraversal(%q) = true", bad)
		}
	}
	for _, ok := range []string{"/Users/alice/Downloads", "file..name.txt", "/tmp/a.b"} {
		if ContainsTraversal(ok) {
			t.Errorf("expected ContainsTraversal(%q) = false", ok)
		}
	}
}

func TestHardLinkTracker(t *testing.T) {
	tr := NewHardLinkTracker()
	if tr.MarkAndCheck(1, 100, 1) {
		t.Fatal("single-link file must not be marked duplicate")
	}
	if tr.MarkAndCheck(1, 200, 2) {
		t.Fatal("first sight of hard link must not be marked duplicate")
	}
	if !tr.MarkAndCheck(1, 200, 2) {
		t.Fatal("second sight of same hard link inode must be marked duplicate")
	}
	if tr.MarkAndCheck(2, 200, 2) {
		t.Fatal("different device ID must not collide")
	}
}

func TestVerifyNoSymlinkBelowRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	canonRoot, _, err := CanonicalDir(root)
	if err != nil {
		t.Fatal(err)
	}
	realDir := filepath.Join(canonRoot, "sub")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realFile := filepath.Join(realDir, "ok.txt")
	if err := os.WriteFile(realFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNoSymlinkBelowRoot(canonRoot, realFile); err != nil {
		t.Fatalf("unexpected error on real path: %v", err)
	}

	linkDir := filepath.Join(canonRoot, "escape")
	if err := os.Symlink(outside, linkDir); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNoSymlinkBelowRoot(canonRoot, filepath.Join(linkDir, "secret.txt")); err == nil {
		t.Fatal("expected symlink parent escape to fail")
	}
	linkFile := filepath.Join(canonRoot, "leaf")
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNoSymlinkBelowRoot(canonRoot, linkFile); err == nil {
		t.Fatal("expected symlink leaf to fail")
	}
}

func TestExpandHome(t *testing.T) {
	if got := ExpandHome("$HOME/Library/Caches", "/Users/test"); got != "/Users/test/Library/Caches" {
		t.Fatalf("got %q", got)
	}
	if got := ExpandHome("~/Downloads", "/Users/test"); got != "/Users/test/Downloads" {
		t.Fatalf("got %q", got)
	}
}
