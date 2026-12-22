package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/models"
)

func BenchmarkScanSyntheticTree(b *testing.B) {
	root := b.TempDir()
	payload := make([]byte, 4096)
	for i := 0; i < 20; i++ {
		dir := filepath.Join(root, fmt.Sprintf("dir_%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		for j := 0; j < 25; j++ {
			f := filepath.Join(dir, fmt.Sprintf("file_%02d.txt", j))
			if err := os.WriteFile(f, payload, 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}

	s := New(root)
	opts := models.ScanOptions{
		Mode:        models.ScanModeCustom,
		Roots:       []string{root},
		Concurrency: 4,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum := s.Scan(context.Background(), opts, nil)
		if sum.TotalFiles != 500 {
			b.Fatalf("expected 500 files, got %d", sum.TotalFiles)
		}
	}
}
