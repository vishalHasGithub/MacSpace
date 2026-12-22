package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	_ "github.com/mattn/go-sqlite3"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/preemynence/macspace/internal/analyzer"
	"github.com/preemynence/macspace/internal/applications"
	"github.com/preemynence/macspace/internal/categorizer"
	"github.com/preemynence/macspace/internal/cleanup"
	"github.com/preemynence/macspace/internal/config"
	"github.com/preemynence/macspace/internal/database"
	"github.com/preemynence/macspace/internal/duplicates"
	"github.com/preemynence/macspace/internal/models"
	"github.com/preemynence/macspace/internal/platform/darwin"
	"github.com/preemynence/macspace/internal/rules"
	"github.com/preemynence/macspace/internal/scanner"
	"github.com/preemynence/macspace/internal/security"
)

// MacSpaceService exposes strictly typed, safe domain operations to the native WebKit UI.
// No generic command execution or unrestricted deletion methods exist.
type MacSpaceService struct {
	app        *application.App
	homeDir    string
	osVersion  string
	configPath string
	dbPath     string
	ruleFS     fs.FS

	mu         sync.Mutex
	cfg        models.AppConfig
	db         *database.Store
	scanner    *scanner.Scanner
	categories *categorizer.Registry
	dupFinder  *duplicates.Finder
	appMgr     *applications.Manager
	devTools   *analyzer.DevToolsAnalyzer
	validator  *security.Validator
	rulesEng   *rules.Engine
	executor   *cleanup.Executor

	scanCancel    context.CancelFunc
	dupCancel     context.CancelFunc
	cleanupCancel context.CancelFunc

	lastScan       *models.ScanSummary
	lastDups       *models.DuplicateScanResult
	lastApps       []models.AppInfo
	lastDevTools   []models.DevToolInfo
	candidateIndex map[string]models.CleanupCandidate
	hasDevTools    bool
}

// NewMacSpaceService initializes all subsystems cleanly without touching user files.
func NewMacSpaceService(ruleFS fs.FS) *MacSpaceService {
	home, _ := os.UserHomeDir()
	osVer := darwin.OSVersion()
	cfgPath, _ := config.DefaultConfigPath()
	dbPath, _ := config.DefaultDatabasePath()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		cfg = config.Default()
	}

	validator := security.NewValidator(home)
	re := rules.NewEngine(home, osVer, validator)
	if ruleFS != nil {
		_ = re.LoadFromFS(ruleFS, "resources/rules")
	}

	var store *database.Store
	if dbPath != "" {
		if st, err := database.Open("sqlite3", dbPath); err == nil {
			store = st
			_ = store.PruneOlderThan(cfg.HistoryRetentionDays)
		}
	}

	catPath, _ := config.DefaultCategoriesPath()
	catReg := categorizer.NewDefaultRegistry()
	if catPath != "" {
		_ = catReg.LoadUserOverrides(catPath)
	}

	sc := scanner.New(home)
	sc.Registry = catReg

	s := &MacSpaceService{
		homeDir:        home,
		osVersion:      osVer,
		configPath:     cfgPath,
		dbPath:         dbPath,
		ruleFS:         ruleFS,
		cfg:            cfg,
		db:             store,
		scanner:        sc,
		categories:     catReg,
		dupFinder:      duplicates.New(home),
		appMgr:         applications.NewManager(home),
		devTools:       analyzer.NewDevToolsAnalyzer(home),
		validator:      validator,
		rulesEng:       re,
		executor:       cleanup.NewExecutor(validator),
		candidateIndex: make(map[string]models.CleanupCandidate),
	}

	// Quick check whether developer ecosystems are present to toggle sidebar visibility.
	tools, _ := s.devTools.Detect(nil)
	s.hasDevTools = len(tools) > 0
	return s
}

func (s *MacSpaceService) attachApp(app *application.App) {
	s.app = app
}

// ServiceStartup implements Wails v3 ServiceStartup hook.
func (s *MacSpaceService) ServiceStartup(ctx context.Context, opts application.ServiceOptions) error {
	return nil
}

// ServiceShutdown closes SQLite and cancels any active background scans.
func (s *MacSpaceService) ServiceShutdown() error {
	s.CancelScan()
	s.CancelDuplicateScan()
	s.CancelCleanup()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// GetMeta returns static application, OS, and privacy metadata.
func (s *MacSpaceService) GetMeta() models.AppMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	return models.AppMeta{
		Name:         config.AppName,
		Tagline:      config.AppTagline,
		Version:      config.AppVersion,
		PrivacyNote:  "100% offline. No accounts, telemetry, analytics, cloud calls, or external CDNs.",
		OSVersion:    s.osVersion,
		Arch:         runtime.GOARCH,
		ConfigPath:   s.configPath,
		DatabasePath: s.dbPath,
		HasDevTools:  s.hasDevTools,
	}
}

// GetPrimaryVolume returns accurate APFS capacity metrics for the main volume.
func (s *MacSpaceService) GetPrimaryVolume() (models.VolumeInfo, error) {
	return darwin.PrimaryVolumeInfo()
}

// GetVolumes returns mounted volumes with APFS container deduplication.
func (s *MacSpaceService) GetVolumes() []models.VolumeInfo {
	return darwin.ListVolumes()
}

// GetConfig returns sanitized user preferences.
func (s *MacSpaceService) GetConfig() models.AppConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// SaveConfig validates, persists, and returns updated preferences.
func (s *MacSpaceService) SaveConfig(cfg models.AppConfig) (models.AppConfig, error) {
	cfg = config.Sanitize(cfg)
	if err := config.Save(s.configPath, cfg); err != nil {
		return s.cfg, err
	}
	s.mu.Lock()
	s.cfg = cfg
	db := s.db
	s.mu.Unlock()
	if db != nil {
		_ = db.PruneOlderThan(cfg.HistoryRetentionDays)
	}
	return cfg, nil
}

// SelectDirectory opens the native macOS folder picker.
func (s *MacSpaceService) SelectDirectory(title string) (string, error) {
	if s.app == nil {
		return "", errors.New("application dialog unavailable")
	}
	if title == "" {
		title = "Select Directory to Scan"
	}
	path, err := s.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// StartScan executes a read-only storage scan, emitting throttled progress events.
func (s *MacSpaceService) StartScan(mode string, customRoot string) (models.ScanSummary, error) {
	s.mu.Lock()
	if s.scanCancel != nil {
		s.scanCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.scanCancel = cancel
	cfg := s.cfg
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.scanCancel = nil
		s.mu.Unlock()
	}()

	opts := models.ScanOptions{
		Mode:              models.ScanMode(mode),
		ExcludedPaths:     cfg.ExcludedPaths,
		Concurrency:       cfg.ScanConcurrency,
		MinLargeFileBytes: cfg.MinLargeFileBytes,
		MaxDepth:          cfg.DefaultScanDepth,
	}
	if opts.Mode == models.ScanModeCustom {
		if customRoot == "" {
			return models.ScanSummary{}, errors.New("no directory selected")
		}
		opts.Roots = []string{customRoot}
		opts.AllowExternalMount = true
	}

	summary := s.scanner.Scan(ctx, opts, func(prog models.ScanProgress) {
		if s.app != nil {
			s.app.Event.Emit("macspace:scan-progress", prog)
		}
	})

	// Index large files & downloads as server-side manual-review candidates.
	s.mu.Lock()
	s.lastScan = &summary
	for _, lf := range summary.LargeFiles {
		id := makeID("lf", lf.Path)
		s.candidateIndex[id] = models.CleanupCandidate{
			ID:             id,
			DisplayName:    lf.Name,
			Category:       lf.Category,
			Path:           lf.Path,
			AllowedRoot:    lf.ParentDir,
			Source:         "large_file",
			LogicalSize:    lf.LogicalSize,
			AllocatedSize:  lf.AllocatedSize,
			FileCount:      1,
			Risk:           models.RiskReviewRequired,
			AutoSelectable: false,
			Reversible:     true,
			Regeneration:   "Manual user file. Verify it is no longer needed before moving to Trash.",
			Explanation:    "Identified by Large Files finder. Large files are never selected automatically.",
			HandlerID:      "trash_validated_path",
			Identity:       lf.Identity,
		}
	}
	for _, dl := range summary.Downloads {
		id := makeID("dl", dl.Path)
		s.candidateIndex[id] = models.CleanupCandidate{
			ID:             id,
			DisplayName:    dl.Name,
			Category:       models.CategoryDownloads,
			Path:           dl.Path,
			AllowedRoot:    filepath.Dir(dl.Path),
			Source:         "download",
			LogicalSize:    dl.LogicalSize,
			AllocatedSize:  dl.AllocatedSize,
			FileCount:      1,
			Risk:           models.RiskReviewRequired,
			AutoSelectable: false,
			Reversible:     true,
			Regeneration:   "Keep installers or archives you may need to reinstall later.",
			Explanation:    fmt.Sprintf("Found in Downloads (%s, %d days old). Never deleted automatically.", dl.Kind, dl.AgeDays),
			HandlerID:      "trash_validated_path",
			Identity:       dl.Identity,
		}
	}
	db := s.db
	s.mu.Unlock()

	if db != nil && !summary.Cancelled {
		_ = db.SaveScan(summary)
	}
	return summary, nil
}

// CancelScan cancels any running filesystem scan.
func (s *MacSpaceService) CancelScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scanCancel != nil {
		s.scanCancel()
	}
}

// GetLastScan returns the most recent in-memory scan summary, if any.
func (s *MacSpaceService) GetLastScan() *models.ScanSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastScan
}

// CandidateView wraps a CleanupCandidate with stable server-issued ID for UI views.
type RecommendationsResponse struct {
	Candidates      []models.CleanupCandidate `json:"candidates"`
	RejectedRules   int                       `json:"rejectedRules"`
	LoadedRuleCount int                       `json:"loadedRuleCount"`
	TotalLowRisk    int64                     `json:"totalLowRiskBytes"`
	TotalReview     int64                     `json:"totalReviewBytes"`
	Notice          string                    `json:"notice"`
}

// GetRecommendations evaluates validated JSON rules in read-only mode.
func (s *MacSpaceService) GetRecommendations() RecommendationsResponse {
	running := darwin.RunningBundleIDs()
	cands := s.rulesEng.Evaluate(running)

	var lowBytes, reviewBytes int64
	s.mu.Lock()
	for _, c := range cands {
		s.candidateIndex[c.ID] = c
		if c.Risk == models.RiskLow && c.BlockedReason == "" {
			lowBytes += c.AllocatedSize
		} else if c.Risk == models.RiskReviewRequired {
			reviewBytes += c.AllocatedSize
		}
	}
	s.mu.Unlock()

	return RecommendationsResponse{
		Candidates:      cands,
		RejectedRules:   len(s.rulesEng.Rejected),
		LoadedRuleCount: len(s.rulesEng.Rules),
		TotalLowRisk:    lowBytes,
		TotalReview:     reviewBytes,
		Notice:          "Estimated bytes are based on allocated disk blocks. Moving items to Trash does not free disk space until Trash is emptied.",
	}
}

// GetLargeFileID returns the deterministic server candidate ID for a scanned large file or download.
func (s *MacSpaceService) GetDownloadsAndLargeFiles() map[string][]models.CleanupCandidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string][]models.CleanupCandidate{
		"largeFiles": {},
		"downloads":  {},
	}
	for _, c := range s.candidateIndex {
		if c.Source == "large_file" {
			out["largeFiles"] = append(out["largeFiles"], c)
		} else if c.Source == "download" {
			out["downloads"] = append(out["downloads"], c)
		}
	}
	return out
}

// GetApplications discovers installed macOS applications and recognized data sizes.
func (s *MacSpaceService) GetApplications() []models.AppInfo {
	apps := s.appMgr.Discover()
	s.mu.Lock()
	s.lastApps = apps
	s.mu.Unlock()
	return apps
}

// DevToolsResponse bundles detected tools and Android/Flutter project dependency refs.
type DevToolsResponse struct {
	Tools    []models.DevToolInfo       `json:"tools"`
	Projects []models.AndroidProjectRef `json:"projects"`
}

// GetDeveloperTools inspects local developer ecosystems safely (read-only).
func (s *MacSpaceService) GetDeveloperTools() DevToolsResponse {
	s.mu.Lock()
	projectDirs := append([]string(nil), s.cfg.ProjectScanDirs...)
	s.mu.Unlock()
	tools, projects := s.devTools.Detect(projectDirs)
	s.mu.Lock()
	s.hasDevTools = len(tools) > 0
	s.lastDevTools = tools
	for _, t := range tools {
		for _, c := range t.Components {
			if c.Risk == models.RiskProtected || c.InUse {
				continue
			}
			st, err := darwin.LstatFile(c.Path)
			if err != nil || st.IsSymlink {
				continue
			}
			s.candidateIndex[c.ID] = models.CleanupCandidate{
				ID:              c.ID,
				DisplayName:     fmt.Sprintf("%s — %s", t.Name, c.Name),
				Category:        models.CategoryDeveloperTools,
				ApplicationName: t.Name,
				Path:            c.Path,
				AllowedRoot:     filepath.Dir(c.Path),
				Source:          "developer_tool",
				LogicalSize:     c.SizeBytes,
				AllocatedSize:   c.SizeBytes,
				FileCount:       1,
				Risk:            c.Risk,
				AutoSelectable:  false,
				Reversible:      true,
				Regeneration:    c.Note,
				Explanation:     fmt.Sprintf("Developer component under %s. Review carefully before moving to Trash.", t.RootPath),
				HandlerID:       "trash_validated_path",
				Identity:        st.ToIdentity(),
			}
		}
	}
	s.mu.Unlock()
	return DevToolsResponse{Tools: tools, Projects: projects}
}

// GetTrashInfo inspects ~/.Trash in read-only mode.
func (s *MacSpaceService) GetTrashInfo() models.TrashInfo {
	return analyzer.InspectTrash(s.homeDir)
}

// StartDuplicateScan performs staged exact duplicate detection across selected or user folders.
func (s *MacSpaceService) StartDuplicateScan(roots []string, minSizeBytes int64) (models.DuplicateScanResult, error) {
	s.mu.Lock()
	if s.dupCancel != nil {
		s.dupCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.dupCancel = cancel
	cfg := s.cfg
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.dupCancel = nil
		s.mu.Unlock()
	}()

	if len(roots) == 0 {
		roots = []string{
			filepath.Join(s.homeDir, "Downloads"),
			filepath.Join(s.homeDir, "Documents"),
			filepath.Join(s.homeDir, "Desktop"),
			filepath.Join(s.homeDir, "Pictures"),
		}
	}
	if minSizeBytes <= 0 {
		minSizeBytes = cfg.MinDuplicateBytes
	}

	res := s.dupFinder.Find(ctx, duplicates.Options{
		Roots:         roots,
		MinSizeBytes:  minSizeBytes,
		ExcludedPaths: cfg.ExcludedPaths,
	})

	s.mu.Lock()
	s.lastDups = &res
	for _, g := range res.Groups {
		for _, f := range g.Files {
			id := makeID("dup", f.Path)
			s.candidateIndex[id] = models.CleanupCandidate{
				ID:             id,
				DisplayName:    f.Name,
				Category:       models.CategoryUnknown,
				Path:           f.Path,
				AllowedRoot:    f.ParentDir,
				Source:         "duplicate",
				LogicalSize:    f.LogicalSize,
				AllocatedSize:  f.AllocatedSize,
				FileCount:      1,
				Risk:           models.RiskReviewRequired,
				AutoSelectable: false,
				Reversible:     true,
				Regeneration:   "At least one copy must remain in the duplicate group.",
				Explanation:    fmt.Sprintf("Exact SHA-256 and byte-verified duplicate (group %s).", g.GroupID),
				HandlerID:      "trash_validated_path",
				Identity:       f.Identity,
			}
		}
	}
	s.mu.Unlock()
	return res, nil
}

// CancelDuplicateScan cancels an active duplicate scan.
func (s *MacSpaceService) CancelDuplicateScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dupCancel != nil {
		s.dupCancel()
	}
}

// GetDuplicateCandidateIDs maps duplicate file paths to their server-issued candidate IDs.
func (s *MacSpaceService) GetDuplicateCandidateIDs() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := make(map[string]string)
	for id, c := range s.candidateIndex {
		if c.Source == "duplicate" {
			m[c.Path] = id
		}
	}
	return m
}

// CreateCleanupPlan builds an immutable plan strictly from server-issued candidate IDs.
// Arbitrary raw paths from the frontend are NEVER accepted.
func (s *MacSpaceService) CreateCleanupPlan(candidateIDs []string, dryRun bool, permanentDelete bool) (*models.CleanupPlan, error) {
	if len(candidateIDs) == 0 {
		return nil, errors.New("select at least one item to review")
	}
	s.mu.Lock()
	var items []models.CleanupCandidate
	dupSelected := map[string]int{}
	for _, id := range candidateIDs {
		cand, ok := s.candidateIndex[id]
		if !ok {
			s.mu.Unlock()
			return nil, fmt.Errorf("unknown or expired item ID %q — please rescan", id)
		}
		items = append(items, cand)
		if cand.Source == "duplicate" && s.lastDups != nil {
			for _, g := range s.lastDups.Groups {
				for _, f := range g.Files {
					if f.Path == cand.Path {
						dupSelected[g.GroupID]++
					}
				}
			}
		}
	}
	// Enforce invariant: retain at least one copy in every duplicate group.
	if s.lastDups != nil {
		for _, g := range s.lastDups.Groups {
			if sel := dupSelected[g.GroupID]; sel >= len(g.Files) {
				s.mu.Unlock()
				return nil, fmt.Errorf("must retain at least one copy in duplicate group %s", g.GroupID)
			}
		}
	}
	s.mu.Unlock()

	return s.executor.CreatePlan(items, dryRun, permanentDelete)
}

// ExecuteCleanupPlan executes a previously created immutable plan after explicit confirmation.
func (s *MacSpaceService) ExecuteCleanupPlan(planID string, confirmed bool, permanentConfirmed bool) (models.CleanupResult, error) {
	s.mu.Lock()
	if s.cleanupCancel != nil {
		s.cleanupCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cleanupCancel = cancel
	db := s.db
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.cleanupCancel = nil
		s.mu.Unlock()
	}()

	running := darwin.RunningBundleIDs()
	res, err := s.executor.Execute(ctx, planID, confirmed, permanentConfirmed, running)
	if err != nil {
		return res, err
	}
	if db != nil {
		_ = db.SaveCleanup(res)
	}
	return res, nil
}

// CancelCleanup requests cancellation between cleanup operations.
func (s *MacSpaceService) CancelCleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cleanupCancel != nil {
		s.cleanupCancel()
	}
}

// RevealInFinder reveals a validated existing path in Finder.
func (s *MacSpaceService) RevealInFinder(path string) error {
	valid, err := s.validator.ValidateRevealPath(path)
	if err != nil {
		return err
	}
	return darwin.RevealInFinder(valid)
}

// OpenDirectory opens a validated existing directory in Finder.
func (s *MacSpaceService) OpenDirectory(dir string) error {
	valid, err := s.validator.ValidateRevealPath(dir)
	if err != nil {
		return err
	}
	return darwin.OpenDirectory(valid)
}

// GetScanHistory returns persisted scan history records.
func (s *MacSpaceService) GetScanHistory() ([]models.ScanHistoryRecord, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return []models.ScanHistoryRecord{}, nil
	}
	return db.ListScans(30)
}

// GetCleanupHistory returns persisted cleanup history records.
func (s *MacSpaceService) GetCleanupHistory() ([]models.CleanupHistoryRecord, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return []models.CleanupHistoryRecord{}, nil
	}
	return db.ListCleanups(50)
}

// ClearScanHistory deletes all local scan history records.
func (s *MacSpaceService) ClearScanHistory() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}
	return db.ClearScanHistory()
}

// ClearCleanupHistory deletes all local cleanup history records.
func (s *MacSpaceService) ClearCleanupHistory() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}
	return db.ClearCleanupHistory()
}

// ResetDatabase clears all persisted history and resets preferences to safe defaults.
func (s *MacSpaceService) ResetDatabase() error {
	s.mu.Lock()
	db := s.db
	cfgPath := s.configPath
	s.cfg = config.Default()
	s.mu.Unlock()
	if db != nil {
		if err := db.Reset(); err != nil {
			return err
		}
	}
	return config.Save(cfgPath, config.Default())
}

// CreateAppUninstallPlan builds a Trash-first immutable cleanup plan for a user-installed app.
// Refuses system apps, MacSpace itself, and currently running applications.
func (s *MacSpaceService) CreateAppUninstallPlan(appPath string, includeCaches bool, dryRun bool) (*models.CleanupPlan, error) {
	s.mu.Lock()
	var target *models.AppInfo
	for i := range s.lastApps {
		if s.lastApps[i].Path == appPath {
			cp := s.lastApps[i]
			target = &cp
			break
		}
	}
	s.mu.Unlock()
	if target == nil {
		return nil, errors.New("application not found in current list — please refresh Applications")
	}
	if target.BundleID == "com.preemynence.macspace" {
		return nil, errors.New("MacSpace cannot uninstall itself")
	}
	running := darwin.RunningBundleIDs()
	if target.BundleID != "" && running[lowerStr(target.BundleID)] {
		return nil, fmt.Errorf("%s is currently running — quit it before uninstalling", target.Name)
	}
	userApps := filepath.Join(s.homeDir, "Applications")
	parent := filepath.Dir(target.Path)
	if parent != "/Applications" && parent != userApps {
		return nil, errors.New("only apps directly inside /Applications or ~/Applications can be uninstalled")
	}
	st, err := darwin.LstatFile(target.Path)
	if err != nil || !st.IsDir || st.IsSymlink {
		return nil, errors.New("could not verify application bundle identity")
	}

	items := []models.CleanupCandidate{
		{
			ID:              makeID("app", target.Path),
			DisplayName:     fmt.Sprintf("%s.app (%s)", target.Name, target.Version),
			Category:        models.CategoryApplications,
			ApplicationName: target.Name,
			Path:            target.Path,
			AllowedRoot:     parent,
			Source:          "app_uninstall",
			LogicalSize:     target.BundleSize,
			AllocatedSize:   target.BundleSize,
			FileCount:       1,
			Risk:            models.RiskReviewRequired,
			AutoSelectable:  false,
			Reversible:      true,
			Regeneration:    "Moving to Trash keeps the app recoverable until Trash is emptied.",
			Explanation:     "Removes the application bundle only. Shared dependencies and Application Support user data are not deleted automatically.",
			HandlerID:       "trash_validated_path",
			Identity:        st.ToIdentity(),
		},
	}

	if includeCaches {
		for _, cp := range target.CachePaths {
			cst, err := darwin.LstatFile(cp)
			if err != nil || cst.IsSymlink {
				continue
			}
			items = append(items, models.CleanupCandidate{
				ID:              makeID("appcache", cp),
				DisplayName:     fmt.Sprintf("%s Cache", target.Name),
				Category:        models.CategoryAppCaches,
				ApplicationName: target.Name,
				Path:            cp,
				AllowedRoot:     filepath.Dir(cp),
				Source:          "app_uninstall",
				LogicalSize:     target.CacheSize,
				AllocatedSize:   target.CacheSize,
				FileCount:       1,
				Risk:            models.RiskLow,
				AutoSelectable:  false,
				Reversible:      true,
				Regeneration:    "App cache is removed cleanly alongside the app.",
				Explanation:     "Recognized app cache folder under ~/Library/Caches only. Support data and preferences remain untouched.",
				HandlerID:       "trash_validated_path",
				Identity:        cst.ToIdentity(),
			})
		}
	}

	return s.executor.CreatePlan(items, dryRun, false)
}

// DevToolCommandResult reports the output of an allowlisted official developer CLI command.
type DevToolCommandResult struct {
	ActionID string `json:"actionId"`
	Command  string `json:"command"`
	Success  bool   `json:"success"`
	Output   string `json:"output"`
}

// RunDevToolCommand executes ONLY strictly allowlisted, shell-free official maintenance commands
// after explicit user confirmation.
func (s *MacSpaceService) RunDevToolCommand(actionID string, confirmed bool) (DevToolCommandResult, error) {
	if !confirmed {
		return DevToolCommandResult{}, errors.New("explicit user confirmation is required")
	}
	var bin string
	var args []string
	var label string

	switch actionID {
	case "brew_cleanup":
		bin, args, label = "brew", []string{"cleanup", "--prune=all"}, "brew cleanup --prune=all"
	case "simctl_delete_unavailable":
		bin, args, label = "/usr/bin/xcrun", []string{"simctl", "delete", "unavailable"}, "xcrun simctl delete unavailable"
	case "go_clean_modcache":
		bin, args, label = "go", []string{"clean", "-modcache"}, "go clean -modcache"
	default:
		return DevToolCommandResult{}, fmt.Errorf("unsupported or disallowed action %q", actionID)
	}

	exe, err := exec.LookPath(bin)
	if err != nil {
		return DevToolCommandResult{ActionID: actionID, Command: label, Success: false, Output: "Tool not found on PATH."}, err
	}
	cmd := exec.Command(exe, args...)
	out, err := cmd.CombinedOutput()
	res := DevToolCommandResult{
		ActionID: actionID,
		Command:  label,
		Success:  err == nil,
		Output:   string(out),
	}
	if err != nil && res.Output == "" {
		res.Output = err.Error()
	}
	if len(res.Output) > 4000 {
		res.Output = res.Output[:4000] + "\n…(truncated)"
	}
	return res, nil
}

func lowerStr(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 32
		}
	}
	return string(b)
}

// GetCategoryConfig returns the merged built-in + user-configurable categories and extension map.
func (s *MacSpaceService) GetCategoryConfig() models.CategoryConfigSnapshot {
	return s.categories.Snapshot()
}

// SetExtensionMapping saves a personal extension -> category override in categories.json.
func (s *MacSpaceService) SetExtensionMapping(ext, categoryID string) (models.CategoryConfigSnapshot, error) {
	if err := s.categories.SetExtension(ext, categoryID); err != nil {
		return s.categories.Snapshot(), err
	}
	return s.categories.Snapshot(), nil
}

// RemoveExtensionOverride removes a personal override, restoring the built-in default if present.
func (s *MacSpaceService) RemoveExtensionOverride(ext string) (models.CategoryConfigSnapshot, error) {
	if err := s.categories.ResetExtension(ext); err != nil {
		return s.categories.Snapshot(), err
	}
	return s.categories.Snapshot(), nil
}

// AddCustomCategory creates or updates a user-defined category in categories.json.
func (s *MacSpaceService) AddCustomCategory(id, label, color, description string) (models.CategoryConfigSnapshot, error) {
	if _, err := s.categories.AddCustomCategory(id, label, color, description); err != nil {
		return s.categories.Snapshot(), err
	}
	return s.categories.Snapshot(), nil
}

// ResetCategoryOverrides clears user category overrides and restores built-in defaults.
func (s *MacSpaceService) ResetCategoryOverrides() (models.CategoryConfigSnapshot, error) {
	if err := s.categories.ResetAll(); err != nil {
		return s.categories.Snapshot(), err
	}
	return s.categories.Snapshot(), nil
}

func makeID(prefix, path string) string {
	sum := sha256.Sum256([]byte(prefix + "::" + path))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}
