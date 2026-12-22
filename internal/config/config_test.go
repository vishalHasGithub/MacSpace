package config

import (
	"path/filepath"
	"testing"

	"github.com/preemynence/macspace/internal/models"
)

func TestSanitizeClampsAndEnforcesSecurityGuardrails(t *testing.T) {
	cfg := Sanitize(models.AppConfig{
		Theme:                "neon",
		DefaultScanDepth:     999,
		ScanConcurrency:      100,
		MinLargeFileBytes:    10,
		MinDuplicateBytes:    2,
		HistoryRetentionDays: 1,
		RequireConfirmDialog: false, // Must be forced back to true!
		ExcludedPaths:        []string{"relative/path", "/tmp/ok", "/tmp/ok", "bad\x00path"},
		ProjectScanDirs:      []string{"/Users/alice/Projects", "nope"},
	})
	if cfg.Theme != "system" {
		t.Fatalf("expected theme fallback system, got %q", cfg.Theme)
	}
	if cfg.ScanConcurrency != MaxConcurrency {
		t.Fatalf("expected concurrency clamped to %d, got %d", MaxConcurrency, cfg.ScanConcurrency)
	}
	if cfg.DefaultScanDepth != 16 {
		t.Fatalf("expected depth fallback 16, got %d", cfg.DefaultScanDepth)
	}
	if !cfg.RequireConfirmDialog {
		t.Fatal("RequireConfirmDialog must never be disabled via config")
	}
	if len(cfg.ExcludedPaths) != 1 || cfg.ExcludedPaths[0] != "/tmp/ok" {
		t.Fatalf("unexpected ExcludedPaths: %+v", cfg.ExcludedPaths)
	}
	if len(cfg.ProjectScanDirs) != 1 {
		t.Fatalf("unexpected ProjectScanDirs: %+v", cfg.ProjectScanDirs)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	in := Default()
	in.Theme = "dark"
	in.ShowDeveloperTools = true
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if out.Theme != "dark" || !out.ShowDeveloperTools {
		t.Fatalf("unexpected loaded config: %+v", out)
	}
}
