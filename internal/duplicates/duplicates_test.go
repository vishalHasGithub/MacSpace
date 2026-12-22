package duplicates

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateDetectionPipeline(t *testing.T) {
	root := t.TempDir()
	same := bytes.Repeat([]byte("DUPLICATE-DATA-BLOCK-"), 200)
	diff := append(bytes.Repeat([]byte("DUPLICATE-DATA-BLOCK-"), 199), []byte("DIFFERENT-DATA-BLOCK!")...)

	a := filepath.Join(root, "a.bin")
	b := filepath.Join(root, "b.bin")
	c := filepath.Join(root, "c.bin")
	hl := filepath.Join(root, "a_hardlink.bin")

	if err := os.WriteFile(a, same, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, same, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c, diff, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, hl); err != nil {
		t.Fatal(err)
	}

	res := New(root).Find(context.Background(), Options{
		Roots:        []string{root},
		MinSizeBytes: 1024,
	})
	if res.HardLinksSkipped != 1 {
		t.Fatalf("expected 1 hard link skipped, got %d", res.HardLinksSkipped)
	}
	if len(res.Groups) != 1 {
		t.Fatalf("expected 1 duplicate group, got %d", len(res.Groups))
	}
	if len(res.Groups[0].Files) != 2 {
		t.Fatalf("expected 2 independent files in group, got %d", len(res.Groups[0].Files))
	}
	if res.TotalDuplicates != 1 {
		t.Fatalf("expected TotalDuplicates=1, got %d", res.TotalDuplicates)
	}
}
