//go:build darwin

package darwin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrimaryVolumeInfoAndLstat(t *testing.T) {
	vi, err := PrimaryVolumeInfo()
	if err != nil {
		t.Fatalf("PrimaryVolumeInfo failed: %v", err)
	}
	if vi.TotalBytes == 0 || vi.AvailableBytes == 0 {
		t.Fatalf("unexpected zero volume capacity: %+v", vi)
	}

	tmp := filepath.Join(t.TempDir(), "sample.bin")
	if err := os.WriteFile(tmp, []byte("hello macspace"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := LstatFile(tmp)
	if err != nil {
		t.Fatalf("LstatFile failed: %v", err)
	}
	if !st.IsRegular || st.IsSymlink || st.IsDir || st.LogicalSize != 14 {
		t.Fatalf("unexpected FileStat: %+v", st)
	}
}
