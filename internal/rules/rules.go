package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/preemynence/macspace/internal/filesystem"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
	"github.com/preemynence/macspace/internal/security"
)

const SupportedSchemaVersion = 1

var (
	ruleIDRe = regexp.MustCompile(`^[a-z0-9._-]+$`)
	semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

	// TrustedHandlers is the strict allowlist of predefined Go cleanup handlers.
	// JSON rules can NEVER introduce shell commands or arbitrary executables.
	TrustedHandlers = map[string]bool{
		"read_only_estimate":    true,
		"trash_validated_path":  true,
		"developer_sdk_command": true,
	}

	validCategories = map[models.Category]bool{
		models.CategoryApplications:    true,
		models.CategoryDocuments:       true,
		models.CategoryEbooks:          true,
		models.CategoryImages:          true,
		models.CategoryVideos:          true,
		models.CategoryAudio:           true,
		models.CategoryDesignCreative:  true,
		models.CategoryModels3D:        true,
		models.CategoryFonts:           true,
		models.CategoryGames:           true,
		models.CategoryBackups:         true,
		models.CategoryAIModels:        true,
		models.CategoryDatabasesData:   true,
		models.CategoryMailMessages:    true,
		models.CategoryDownloads:       true,
		models.CategoryArchives:        true,
		models.CategoryInstallers:      true,
		models.CategoryAppCaches:       true,
		models.CategoryAppSupport:      true,
		models.CategoryDeveloperTools:  true,
		models.CategoryVirtualMachines: true,
		models.CategoryContainers:      true,
		models.CategoryLogs:            true,
		models.CategoryTempFiles:       true,
		models.CategoryTrash:           true,
		models.CategoryCloudManaged:    true,
		models.CategorySystemFiles:     true,
		models.CategoryUnknown:         true,
	}
)

// ValidationError reports why a rule failed closed.
type ValidationError struct {
	RuleID string
	File   string
	Reason string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("rule %s (%s): %s", e.RuleID, e.File, e.Reason)
}

// Engine loads, validates, and evaluates declarative JSON cleanup rules.
type Engine struct {
	HomeDir   string
	OSVersion string
	Validator *security.Validator
	Rules     []models.Rule
	Rejected  []ValidationError
}

// NewEngine creates a rule engine for the current host.
func NewEngine(homeDir, osVersion string, validator *security.Validator) *Engine {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if validator == nil {
		validator = security.NewValidator(homeDir)
	}
	return &Engine{
		HomeDir:   homeDir,
		OSVersion: osVersion,
		Validator: validator,
	}
}

// LoadFromFS parses and strictly validates all *.json files in ruleFS.
func (e *Engine) LoadFromFS(ruleFS fs.FS, dir string) error {
	entries, err := fs.ReadDir(ruleFS, dir)
	if err != nil {
		return err
	}
	seenIDs := map[string]bool{}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, ent.Name())
		data, err := fs.ReadFile(ruleFS, path)
		if err != nil {
			e.Rejected = append(e.Rejected, ValidationError{File: ent.Name(), Reason: err.Error()})
			continue
		}
		rule, err := e.ParseAndValidate(data, ent.Name())
		if err != nil {
			e.Rejected = append(e.Rejected, ValidationError{RuleID: rule.ID, File: ent.Name(), Reason: err.Error()})
			continue
		}
		if seenIDs[rule.ID] {
			e.Rejected = append(e.Rejected, ValidationError{RuleID: rule.ID, File: ent.Name(), Reason: "duplicate rule id"})
			continue
		}
		seenIDs[rule.ID] = true
		e.Rules = append(e.Rules, rule)
	}
	return nil
}

// ParseAndValidate strictly decodes a single JSON rule with DisallowUnknownFields.
func (e *Engine) ParseAndValidate(data []byte, fileName string) (models.Rule, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var r models.Rule
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("invalid JSON schema: %w", err)
	}
	if r.SchemaVersion != SupportedSchemaVersion {
		return r, fmt.Errorf("unsupported schema_version %d", r.SchemaVersion)
	}
	if !ruleIDRe.MatchString(r.ID) {
		return r, fmt.Errorf("invalid rule id %q", r.ID)
	}
	if !semverRe.MatchString(r.Version) {
		return r, fmt.Errorf("invalid semver %q", r.Version)
	}
	if strings.TrimSpace(r.DisplayName) == "" || strings.TrimSpace(r.Description) == "" ||
		strings.TrimSpace(r.UserExplanation) == "" || strings.TrimSpace(r.Regeneration) == "" {
		return r, errors.New("display_name, description, user_explanation, and regeneration are required")
	}
	if !validCategories[r.Category] {
		return r, fmt.Errorf("unknown category %q", r.Category)
	}
	switch r.Risk {
	case models.RiskLow, models.RiskReviewRequired, models.RiskProtected, models.RiskUnknown:
	default:
		return r, fmt.Errorf("invalid risk classification %q", r.Risk)
	}
	if !TrustedHandlers[r.Cleanup.HandlerID] {
		return r, fmt.Errorf("untrusted or unknown handler_id %q", r.Cleanup.HandlerID)
	}
	if r.Cleanup.Strategy != "move_to_trash" && r.Cleanup.Strategy != "read_only_report" && r.Cleanup.Strategy != "sdk_command" {
		return r, fmt.Errorf("invalid cleanup strategy %q", r.Cleanup.Strategy)
	}
	if !r.Cleanup.RequiresConfirmation && r.Cleanup.HandlerID != "read_only_estimate" {
		return r, errors.New("requires_confirmation must be true for cleanup handlers")
	}
	if r.Cleanup.AutoSelectable && r.Risk != models.RiskLow {
		return r, errors.New("auto_selectable is forbidden for non-LOW_RISK rules")
	}
	if !r.Match.ExcludeSymlinks {
		return r, errors.New("exclude_symlinks cannot be disabled")
	}
	if !r.Match.ExcludeCloudPlaceholders {
		return r, errors.New("exclude_cloud_placeholders cannot be disabled")
	}
	if len(r.AllowedRoots) == 0 {
		return r, errors.New("allowed_roots must be non-empty")
	}
	for _, rawRoot := range r.AllowedRoots {
		expanded := filesystem.ExpandHome(rawRoot, e.HomeDir)
		if _, err := e.Validator.ValidateAllowedRoot(expanded); err != nil {
			return r, fmt.Errorf("allowed_root %q rejected: %w", rawRoot, err)
		}
	}
	for _, g := range r.Match.RelativeGlobs {
		if filepath.IsAbs(g) || filesystem.ContainsTraversal(g) {
			return r, fmt.Errorf("invalid relative glob %q", g)
		}
	}
	if r.SupportedMacOS.Min != "" && e.OSVersion != "" && e.OSVersion != "unknown" {
		if compareVersion(e.OSVersion, r.SupportedMacOS.Min) < 0 {
			return r, fmt.Errorf("macOS %s below rule minimum %s", e.OSVersion, r.SupportedMacOS.Min)
		}
	}
	return r, nil
}

// Evaluate scans all allowed roots of loaded rules in read-only mode to emit recommendations.
func (e *Engine) Evaluate(runningBundles map[string]bool) []models.CleanupCandidate {
	var candidates []models.CleanupCandidate
	now := time.Now()

	for _, rule := range e.Rules {
		if rule.Risk == models.RiskProtected {
			continue
		}
		appRunning := false
		for _, bid := range rule.Application.BundleIDs {
			if runningBundles[strings.ToLower(bid)] {
				appRunning = true
				break
			}
		}

		var excluded []string
		for _, ex := range rule.ExcludedPaths {
			excluded = append(excluded, filesystem.ExpandHome(ex, e.HomeDir))
		}

		for _, rawRoot := range rule.AllowedRoots {
			root := filesystem.ExpandHome(rawRoot, e.HomeDir)
			canonRoot, _, err := filesystem.CanonicalDir(root)
			if err != nil {
				continue
			}

			entries, err := os.ReadDir(canonRoot)
			if err != nil {
				continue
			}
			for _, ent := range entries {
				target := filepath.Join(canonRoot, ent.Name())
				if filesystem.IsExcluded(target, excluded) {
					continue
				}
				st, err := darwin.LstatFile(target)
				if err != nil || st.IsSymlink || st.IsCloudPlaceholder {
					continue
				}

				if len(rule.Match.RelativeGlobs) > 0 && !matchAnyGlob(ent.Name(), rule.Match.RelativeGlobs) {
					continue
				}

				if rule.Match.MinAgeHours > 0 {
					mod := time.Unix(0, st.ModTimeUnixNano)
					if now.Sub(mod) < time.Duration(rule.Match.MinAgeHours)*time.Hour {
						continue
					}
				}

				var alloc, logical, count int64
				if st.IsDir {
					logical, alloc, count = measureDirSafe(target, st.Dev)
				} else if st.IsRegular {
					logical = st.LogicalSize
					alloc = st.AllocatedSize
					count = 1
				}
				if logical == 0 && alloc == 0 {
					continue
				}

				autoSel := rule.Cleanup.AutoSelectable && rule.Risk == models.RiskLow && !appRunning
				blocked := ""
				if appRunning && rule.Application.RunningCheck == "warn_and_skip" {
					blocked = fmt.Sprintf("%s is currently running. Quit the application before cleaning.", rule.Application.Name)
					autoSel = false
				}

				candidates = append(candidates, models.CleanupCandidate{
					ID:              candidateID(rule.ID, target),
					RuleID:          rule.ID,
					RuleVersion:     rule.Version,
					DisplayName:     fmt.Sprintf("%s — %s", rule.DisplayName, ent.Name()),
					Category:        rule.Category,
					ApplicationName: rule.Application.Name,
					AppRunning:      appRunning,
					Path:            target,
					AllowedRoot:     canonRoot,
					Source:          "rule",
					LogicalSize:     logical,
					AllocatedSize:   alloc,
					FileCount:       count,
					Risk:            rule.Risk,
					AutoSelectable:  autoSel,
					Reversible:      rule.Cleanup.Reversible,
					Regeneration:    rule.Regeneration,
					Explanation:     rule.UserExplanation,
					HandlerID:       rule.Cleanup.HandlerID,
					Identity:        st.ToIdentity(),
					BlockedReason:   blocked,
				})
			}
		}
	}
	return candidates
}

func matchAnyGlob(name string, globs []string) bool {
	for _, g := range globs {
		if g == "*" {
			return true
		}
		if ok, _ := filepath.Match(g, name); ok {
			return true
		}
	}
	return false
}

func measureDirSafe(root string, rootDev uint64) (logical, alloc, count int64) {
	tracker := filesystem.NewHardLinkTracker()
	var walk func(p string, depth int)
	walk = func(p string, depth int) {
		if depth > 12 {
			return
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return
		}
		for _, ent := range entries {
			full := filepath.Join(p, ent.Name())
			st, err := darwin.LstatFile(full)
			if err != nil || st.IsSymlink || st.Dev != rootDev || st.IsCloudPlaceholder {
				continue
			}
			if st.IsDir {
				walk(full, depth+1)
				continue
			}
			if st.IsRegular {
				count++
				logical += st.LogicalSize
				if !tracker.MarkAndCheck(st.Dev, st.Ino, st.Nlink) {
					alloc += st.AllocatedSize
				}
			}
		}
	}
	walk(root, 0)
	return
}

func candidateID(ruleID, path string) string {
	sum := sha256.Sum256([]byte(ruleID + "::" + path))
	return "cand-" + hex.EncodeToString(sum[:8])
}

func compareVersion(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}
