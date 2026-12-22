package scanner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/models"
)

func TestScanHardLinksSymlinksAndLargeFiles(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// Regular file (64 KB) + hard link pointing to the same inode.
	data := bytes.Repeat([]byte("A"), 64*1024)
	orig := filepath.Join(root, "orig.dmg")
	if err := os.WriteFile(orig, data, 0o644); err != nil {
		t.Fatal(err)
	}
	hl := filepath.Join(root, "hardlink.dmg")
	if err := os.Link(orig, hl); err != nil {
		t.Fatal(err)
	}

	// Symlink to external directory (must NOT be followed).
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "external.bin"), bytes.Repeat([]byte("B"), 128*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "symdir")); err != nil {
		t.Fatal(err)
	}

	s := New(home)
	sum := s.Scan(context.Background(), models.ScanOptions{
		Mode:              models.ScanModeCustom,
		Roots:             []string{root},
		MinLargeFileBytes: 32 * 1024,
		Concurrency:       2,
	}, nil)

	if sum.TotalFiles != 2 {
		t.Fatalf("expected 2 regular files (no symlink traversal), got %d", sum.TotalFiles)
	}
	if sum.Coverage.SymlinksSkipped != 1 {
		t.Fatalf("expected 1 skipped symlink, got %d", sum.Coverage.SymlinksSkipped)
	}
	if sum.Coverage.HardLinksDeduped != 1 {
		t.Fatalf("expected 1 hard link deduped, got %d", sum.Coverage.HardLinksDeduped)
	}
	if len(sum.LargeFiles) != 1 {
		t.Fatalf("expected 1 unique large file after hard-link dedup, got %d", len(sum.LargeFiles))
	}
	if len(sum.Downloads) != 2 {
		t.Fatalf("expected 2 download items, got %d", len(sum.Downloads))
	}
	if sum.Downloads[0].Kind != "dmg" {
		t.Fatalf("expected kind dmg, got %q", sum.Downloads[0].Kind)
	}
}

func TestScanSparseFileLogicalVsAllocated(t *testing.T) {
	home := t.TempDir()
	sp := filepath.Join(home, "sparse.img")
	f, err := os.Create(sp)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(4 * 1024 * 1024); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	sum := New(home).Scan(context.Background(), models.ScanOptions{
		Mode:              models.ScanModeCustom,
		Roots:             []string{home},
		MinLargeFileBytes: 1024 * 1024,
	}, nil)

	if sum.LogicalBytes < 4*1024*1024 {
		t.Fatalf("expected logical >= 4MB, got %d", sum.LogicalBytes)
	}
	if sum.AllocatedBytes < 1024*1024 && len(sum.LargeFiles) != 0 {
		t.Fatalf("sparse file using only %d allocated bytes must not appear as >= 1MB large file", sum.AllocatedBytes)
	}
	if sum.AllocatedBytes >= sum.LogicalBytes {
		t.Logf("note: filesystem preallocated sparse file (logical=%d alloc=%d)", sum.LogicalBytes, sum.AllocatedBytes)
	}
}

func TestScanCancellation(t *testing.T) {
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sum := New(home).Scan(ctx, models.ScanOptions{
		Mode:  models.ScanModeCustom,
		Roots: []string{home},
	}, nil)
	if !sum.Cancelled {
		t.Fatal("expected Cancelled=true when context already cancelled")
	}
}
