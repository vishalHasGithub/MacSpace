package applications

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverSyntheticAppBundleAndCacheSeparation(t *testing.T) {
	home := t.TempDir()
	appsRoot := filepath.Join(t.TempDir(), "Apps")
	bundle := filepath.Join(appsRoot, "DemoApp.app")
	if err := os.MkdirAll(filepath.Join(bundle, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>DemoApp</string>
  <key>CFBundleIdentifier</key><string>com.example.demoapp</string>
  <key>CFBundleShortVersionString</key><string>2.4.1</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "MacOS", "DemoApp"), make([]byte, 4096), 0o755); err != nil {
		t.Fatal(err)
	}

	cacheDir := filepath.Join(home, "Library", "Caches", "com.example.demoapp")
	supportDir := filepath.Join(home, "Library", "Application Support", "com.example.demoapp")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(supportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "c.bin"), make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(supportDir, "db.sqlite"), make([]byte, 16384), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(home)
	found := mgr.Discover(appsRoot)
	var demo *struct {
		name, id, ver          string
		bundle, cache, support int64
	}
	for _, a := range found {
		if a.BundleID == "com.example.demoapp" {
			demo = &struct {
				name, id, ver          string
				bundle, cache, support int64
			}{a.Name, a.BundleID, a.Version, a.BundleSize, a.CacheSize, a.SupportSize}
			break
		}
	}
	if demo == nil {
		t.Fatal("expected synthetic DemoApp to be discovered")
	}
	if demo.name != "DemoApp" || demo.ver != "2.4.1" {
		t.Fatalf("unexpected bundle metadata: %+v", demo)
	}
	if demo.bundle == 0 || demo.cache == 0 || demo.support == 0 {
		t.Fatalf("expected non-zero bundle/cache/support sizes: %+v", demo)
	}
}
