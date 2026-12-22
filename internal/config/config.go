package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/preemynence/macspace/internal/models"
)

const (
	AppName    = "MacSpace"
	AppTagline = "Understand. Review. Reclaim."
	AppVersion = "1.0.0"

	DefaultLargeFileBytes = 100 * 1024 * 1024 // 100 MB
	DefaultDuplicateBytes = 1 * 1024 * 1024   // 1 MB
	MinConcurrency        = 1
	MaxConcurrency        = 8
	DefaultConcurrency    = 4
)

// Default returns safe application defaults.
func Default() models.AppConfig {
	return models.AppConfig{
		Theme:                "system",
		DefaultScanDepth:     16,
		ScanConcurrency:      DefaultConcurrency,
		MinLargeFileBytes:    DefaultLargeFileBytes,
		MinDuplicateBytes:    DefaultDuplicateBytes,
		ExcludedPaths:        []string{},
		ShowDeveloperTools:   false,
		HistoryRetentionDays: 90,
		RequireConfirmDialog: true,
		EnabledModules: []string{
			"browsers",
			"communication",
			"media",
			"creative",
			"productivity",
			"system_caches",
		},
		ProjectScanDirs: []string{},
	}
}

// DataDir returns ~/Library/Application Support/MacSpace.
func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", AppName), nil
}

// DefaultConfigPath returns the standard JSON config path.
func DefaultConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// DefaultDatabasePath returns the standard SQLite database path.
func DefaultDatabasePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "macspace.db"), nil
}

// DefaultCategoriesPath returns the separate user-configurable categories/extensions override file.
func DefaultCategoriesPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "categories.json"), nil
}

// Load reads config JSON from path, returning safe defaults if missing.
func Load(path string) (models.AppConfig, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	var loaded models.AppConfig
	if err := json.Unmarshal(data, &loaded); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return Sanitize(loaded), nil
}

// Save writes sanitized config atomically to path.
func Save(path string, cfg models.AppConfig) error {
	cfg = Sanitize(cfg)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit config: %w", err)
	}
	return nil
}

// Sanitize clamps values to safe bounds and enforces non-disableable security defaults.
func Sanitize(cfg models.AppConfig) models.AppConfig {
	switch cfg.Theme {
	case "light", "dark", "system":
	default:
		cfg.Theme = "system"
	}
	if cfg.DefaultScanDepth < 1 || cfg.DefaultScanDepth > 64 {
		cfg.DefaultScanDepth = 16
	}
	if cfg.ScanConcurrency < MinConcurrency {
		cfg.ScanConcurrency = DefaultConcurrency
	}
	if cfg.ScanConcurrency > MaxConcurrency {
		cfg.ScanConcurrency = MaxConcurrency
	}
	if cfg.MinLargeFileBytes < 1024*1024 {
		cfg.MinLargeFileBytes = DefaultLargeFileBytes
	}
	if cfg.MinDuplicateBytes < 1024 {
		cfg.MinDuplicateBytes = DefaultDuplicateBytes
	}
	if cfg.HistoryRetentionDays < 7 || cfg.HistoryRetentionDays > 3650 {
		cfg.HistoryRetentionDays = 90
	}
	// Security guardrail: confirmation dialogs cannot be disabled via settings.
	cfg.RequireConfirmDialog = true

	cfg.ExcludedPaths = cleanAbsPaths(cfg.ExcludedPaths)
	cfg.ProjectScanDirs = cleanAbsPaths(cfg.ProjectScanDirs)
	if cfg.EnabledModules == nil {
		cfg.EnabledModules = Default().EnabledModules
	}
	return cfg
}

func cleanAbsPaths(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
			continue
		}
		c := filepath.Clean(p)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}
