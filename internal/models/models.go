package models

import "time"

// Category represents a logical storage classification bucket.
type Category string

const (
	CategoryApplications    Category = "applications"
	CategoryDocuments       Category = "documents"
	CategoryEbooks          Category = "ebooks"
	CategoryImages          Category = "images"
	CategoryVideos          Category = "videos"
	CategoryAudio           Category = "audio"
	CategoryDesignCreative  Category = "design_creative"
	CategoryModels3D        Category = "models_3d"
	CategoryFonts           Category = "fonts"
	CategoryGames           Category = "games"
	CategoryBackups         Category = "backups"
	CategoryAIModels        Category = "ai_models"
	CategoryDatabasesData   Category = "databases_data"
	CategoryMailMessages    Category = "mail_messages"
	CategoryDownloads       Category = "downloads"
	CategoryArchives        Category = "archives"
	CategoryInstallers      Category = "installers"
	CategoryAppCaches       Category = "application_caches"
	CategoryAppSupport      Category = "application_support"
	CategoryDeveloperTools  Category = "developer_tools"
	CategoryVirtualMachines Category = "virtual_machines"
	CategoryContainers      Category = "containers"
	CategoryLogs            Category = "logs"
	CategoryTempFiles       Category = "temporary_files"
	CategoryTrash           Category = "trash"
	CategoryCloudManaged    Category = "cloud_managed"
	CategorySystemFiles     Category = "system_files"
	CategoryUnknown         Category = "unknown"
)

// CategoryLabel returns a human-friendly display name for a Category.
func CategoryLabel(c Category) string {
	switch c {
	case CategoryApplications:
		return "Applications"
	case CategoryDocuments:
		return "Documents & Office"
	case CategoryEbooks:
		return "eBooks & Comics"
	case CategoryImages:
		return "Photos & Images"
	case CategoryVideos:
		return "Videos & Cinema"
	case CategoryAudio:
		return "Music & Audio"
	case CategoryDesignCreative:
		return "Design & Creative"
	case CategoryModels3D:
		return "3D & CAD Models"
	case CategoryFonts:
		return "Fonts"
	case CategoryGames:
		return "Games & Entertainment"
	case CategoryBackups:
		return "Device & App Backups"
	case CategoryAIModels:
		return "AI & ML Models"
	case CategoryDatabasesData:
		return "Datasets & Databases"
	case CategoryMailMessages:
		return "Mail & Messages"
	case CategoryDownloads:
		return "Downloads"
	case CategoryArchives:
		return "Archives"
	case CategoryInstallers:
		return "Installers & Disk Images"
	case CategoryAppCaches:
		return "Application Caches"
	case CategoryAppSupport:
		return "Application Support"
	case CategoryDeveloperTools:
		return "Developer Tools"
	case CategoryVirtualMachines:
		return "Virtual Machines"
	case CategoryContainers:
		return "Containers"
	case CategoryLogs:
		return "Logs"
	case CategoryTempFiles:
		return "Temporary Files"
	case CategoryTrash:
		return "Trash"
	case CategoryCloudManaged:
		return "iCloud & Cloud Files"
	case CategorySystemFiles:
		return "System Files"
	default:
		return "Other / Uncategorized"
	}
}

// RiskLevel defines safety classification for cleanup candidates.
type RiskLevel string

const (
	RiskLow            RiskLevel = "LOW_RISK"
	RiskReviewRequired RiskLevel = "REVIEW_REQUIRED"
	RiskProtected      RiskLevel = "PROTECTED"
	RiskUnknown        RiskLevel = "UNKNOWN"
)

// ScanMode indicates the scope of a filesystem scan.
type ScanMode string

const (
	ScanModeQuick  ScanMode = "quick"
	ScanModeDeep   ScanMode = "deep"
	ScanModeCustom ScanMode = "custom"
)

// VolumeInfo captures disk capacity and APFS container details.
type VolumeInfo struct {
	MountPoint      string  `json:"mountPoint"`
	DisplayName     string  `json:"displayName"`
	Filesystem      string  `json:"filesystem"`
	TotalBytes      uint64  `json:"totalBytes"`
	UsedBytes       uint64  `json:"usedBytes"`
	AvailableBytes  uint64  `json:"availableBytes"`
	UsedPercent     float64 `json:"usedPercent"`
	DeviceID        uint64  `json:"deviceId"`
	IsRoot          bool    `json:"isRoot"`
	IsInternal      bool    `json:"isInternal"`
	SharedContainer bool    `json:"sharedContainer"`
	Notes           string  `json:"notes,omitempty"`
}

// FileIdentity snapshots filesystem identity for TOCTOU revalidation.
type FileIdentity struct {
	Dev     uint64 `json:"dev"`
	Ino     uint64 `json:"ino"`
	Mode    uint32 `json:"mode"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTimeUnixNano"`
	IsDir   bool   `json:"isDir"`
	IsLink  bool   `json:"isLink"`
}

// FileEntry holds metadata for a scanned file without storing content.
type FileEntry struct {
	Path               string       `json:"path"`
	Name               string       `json:"name"`
	ParentDir          string       `json:"parentDir"`
	Extension          string       `json:"extension"`
	LogicalSize        int64        `json:"logicalSize"`
	AllocatedSize      int64        `json:"allocatedSize"`
	ModTime            time.Time    `json:"modTime"`
	Category           Category     `json:"category"`
	IsHidden           bool         `json:"isHidden"`
	IsCloudPlaceholder bool         `json:"isCloudPlaceholder"`
	IsSparse           bool         `json:"isSparse"`
	HardLinkCount      uint64       `json:"hardLinkCount"`
	Identity           FileIdentity `json:"identity"`
}

// DirStat summarizes size and item counts for a directory.
type DirStat struct {
	Path          string   `json:"path"`
	Name          string   `json:"name"`
	LogicalSize   int64    `json:"logicalSize"`
	AllocatedSize int64    `json:"allocatedSize"`
	FileCount     int64    `json:"fileCount"`
	DirCount      int64    `json:"dirCount"`
	Category      Category `json:"category"`
	Depth         int      `json:"depth"`
	HasErrors     bool     `json:"hasErrors"`
}

// CategorySummary aggregates disk usage per storage category.
type CategorySummary struct {
	Category      Category `json:"category"`
	Label         string   `json:"label"`
	LogicalSize   int64    `json:"logicalSize"`
	AllocatedSize int64    `json:"allocatedSize"`
	FileCount     int64    `json:"fileCount"`
	SharePercent  float64  `json:"sharePercent"`
}

// CoverageIssue records an unreadable, skipped, or restricted path.
type CoverageIssue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Kind   string `json:"kind"` // permission, symlink_skipped, mount_boundary, cloud_placeholder, io_error
}

// ScanCoverage summarizes how complete a scan was.
type ScanCoverage struct {
	PermissionErrors  int             `json:"permissionErrors"`
	SymlinksSkipped   int             `json:"symlinksSkipped"`
	CloudPlaceholders int             `json:"cloudPlaceholders"`
	MountSkips        int             `json:"mountSkips"`
	IOErrors          int             `json:"ioErrors"`
	HardLinksDeduped  int             `json:"hardLinksDeduped"`
	Completeness      string          `json:"completeness"` // complete, partial, limited
	NeedsFDAHint      bool            `json:"needsFdaHint"`
	Issues            []CoverageIssue `json:"issues"`
	TruncatedIssues   int             `json:"truncatedIssues"`
}

// ScanOptions configures a scan run.
type ScanOptions struct {
	Mode               ScanMode `json:"mode"`
	Roots              []string `json:"roots,omitempty"`
	ExcludedPaths      []string `json:"excludedPaths,omitempty"`
	Concurrency        int      `json:"concurrency,omitempty"`
	MinLargeFileBytes  int64    `json:"minLargeFileBytes,omitempty"`
	MaxDepth           int      `json:"maxDepth,omitempty"`
	AllowExternalMount bool     `json:"allowExternalMount,omitempty"`
}

// ScanProgress is emitted periodically during active scans.
type ScanProgress struct {
	ScanID           string `json:"scanId"`
	Phase            string `json:"phase"`
	CurrentPath      string `json:"currentPath"`
	FilesScanned     int64  `json:"filesScanned"`
	DirsScanned      int64  `json:"dirsScanned"`
	LogicalBytes     int64  `json:"logicalBytes"`
	AllocatedBytes   int64  `json:"allocatedBytes"`
	ReclaimableBytes int64  `json:"reclaimableBytes"`
	PermissionErrors int    `json:"permissionErrors"`
	ElapsedMs        int64  `json:"elapsedMs"`
	Done             bool   `json:"done"`
	Cancelled        bool   `json:"cancelled"`
}

// ScanSummary holds the full bounded snapshot returned after a scan.
type ScanSummary struct {
	ScanID          string            `json:"scanId"`
	Mode            ScanMode          `json:"mode"`
	StartedAt       time.Time         `json:"startedAt"`
	CompletedAt     time.Time         `json:"completedAt"`
	DurationMs      int64             `json:"durationMs"`
	Roots           []string          `json:"roots"`
	TotalFiles      int64             `json:"totalFiles"`
	TotalDirs       int64             `json:"totalDirs"`
	LogicalBytes    int64             `json:"logicalBytes"`
	AllocatedBytes  int64             `json:"allocatedBytes"`
	ReclaimableEst  int64             `json:"reclaimableEstimate"`
	ReclaimableNote string            `json:"reclaimableNote"`
	Categories      []CategorySummary `json:"categories"`
	TopDirectories  []DirStat         `json:"topDirectories"`
	DirectoryIndex  []DirStat         `json:"directoryIndex"`
	LargeFiles      []FileEntry       `json:"largeFiles"`
	Downloads       []DownloadItem    `json:"downloads"`
	Coverage        ScanCoverage      `json:"coverage"`
	Cancelled       bool              `json:"cancelled"`
}

// DownloadItem represents an item in ~/Downloads with installer/age metadata.
type DownloadItem struct {
	Path             string       `json:"path"`
	Name             string       `json:"name"`
	Kind             string       `json:"kind"` // dmg, pkg, zip, tar, app_bundle, document, media, other
	Extension        string       `json:"extension"`
	LogicalSize      int64        `json:"logicalSize"`
	AllocatedSize    int64        `json:"allocatedSize"`
	ModTime          time.Time    `json:"modTime"`
	AgeDays          int          `json:"ageDays"`
	IsDuplicateGroup bool         `json:"isDuplicateGroup"`
	Risk             RiskLevel    `json:"risk"`
	Identity         FileIdentity `json:"identity"`
}

// RuleApplication specifies app matching and running-state behavior.
type RuleApplication struct {
	Name         string   `json:"name"`
	BundleIDs    []string `json:"bundle_ids"`
	RunningCheck string   `json:"running_check"` // none, warn, warn_and_skip
}

// SupportedMacOS constrains rule execution by OS version.
type SupportedMacOS struct {
	Min string `json:"min"`
	Max string `json:"max"`
}

// RuleMatch specifies relative file matching constraints.
type RuleMatch struct {
	RelativeGlobs            []string `json:"relative_globs"`
	MinAgeHours              int      `json:"min_age_hours"`
	EntryTypes               []string `json:"entry_types"` // file, directory
	ExcludeSymlinks          bool     `json:"exclude_symlinks"`
	ExcludeCloudPlaceholders bool     `json:"exclude_cloud_placeholders"`
}

// RuleDependency declares optional dependency analyzer checks.
type RuleDependency struct {
	CheckID string `json:"check_id"` // none, android_ndk_usage, etc.
}

// RuleCleanup defines trusted handler mapping (never shell commands).
type RuleCleanup struct {
	HandlerID            string `json:"handler_id"`
	Strategy             string `json:"strategy"` // move_to_trash, read_only_report, sdk_command
	Reversible           bool   `json:"reversible"`
	RequiresConfirmation bool   `json:"requires_confirmation"`
	AutoSelectable       bool   `json:"auto_selectable"`
}

// Rule is a validated declarative JSON cleanup rule.
type Rule struct {
	SchemaVersion   int             `json:"schema_version"`
	ID              string          `json:"id"`
	Version         string          `json:"version"`
	DisplayName     string          `json:"display_name"`
	Description     string          `json:"description"`
	Category        Category        `json:"category"`
	Application     RuleApplication `json:"application"`
	SupportedMacOS  SupportedMacOS  `json:"supported_macos"`
	AllowedRoots    []string        `json:"allowed_roots"`
	ExcludedPaths   []string        `json:"excluded_paths"`
	Match           RuleMatch       `json:"match"`
	Risk            RiskLevel       `json:"risk"`
	Dependencies    RuleDependency  `json:"dependencies"`
	Cleanup         RuleCleanup     `json:"cleanup"`
	Regeneration    string          `json:"regeneration"`
	UserExplanation string          `json:"user_explanation"`
}

// CleanupCandidate represents a read-only recommendation produced from rules or analyzers.
type CleanupCandidate struct {
	ID              string       `json:"id"`
	RuleID          string       `json:"ruleId"`
	RuleVersion     string       `json:"ruleVersion"`
	DisplayName     string       `json:"displayName"`
	Category        Category     `json:"category"`
	ApplicationName string       `json:"applicationName,omitempty"`
	AppRunning      bool         `json:"appRunning"`
	Path            string       `json:"path"`
	AllowedRoot     string       `json:"allowedRoot"`
	Source          string       `json:"source"` // rule, large_file, duplicate, download, developer_tool
	LogicalSize     int64        `json:"logicalSize"`
	AllocatedSize   int64        `json:"allocatedSize"`
	FileCount       int64        `json:"fileCount"`
	Risk            RiskLevel    `json:"risk"`
	AutoSelectable  bool         `json:"autoSelectable"`
	Reversible      bool         `json:"reversible"`
	Regeneration    string       `json:"regeneration"`
	Explanation     string       `json:"explanation"`
	HandlerID       string       `json:"handlerId"`
	Identity        FileIdentity `json:"identity"`
	BlockedReason   string       `json:"blockedReason,omitempty"`
}

// CleanupPlan is an immutable server-side execution manifest.
type CleanupPlan struct {
	PlanID            string             `json:"planId"`
	CreatedAt         time.Time          `json:"createdAt"`
	DryRun            bool               `json:"dryRun"`
	PermanentDelete   bool               `json:"permanentDelete"`
	Items             []CleanupCandidate `json:"items"`
	EstimatedBytes    int64              `json:"estimatedBytes"`
	ReclaimableNotice string             `json:"reclaimableNotice"`
	Executed          bool               `json:"executed"`
	ExecutedIDs       map[string]bool    `json:"-"`
}

// CleanupItemOutcome records per-item execution result.
type CleanupItemOutcome struct {
	CandidateID   string    `json:"candidateId"`
	DisplayName   string    `json:"displayName"`
	Path          string    `json:"path"`
	Status        string    `json:"status"` // succeeded, failed, skipped, dry_run_ok
	BytesAffected int64     `json:"bytesAffected"`
	Method        string    `json:"method"` // trash, permanent_delete, dry_run
	TrashedPath   string    `json:"trashedPath,omitempty"`
	Message       string    `json:"message,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

// CleanupResult summarizes a completed or cancelled cleanup execution.
type CleanupResult struct {
	PlanID          string               `json:"planId"`
	DryRun          bool                 `json:"dryRun"`
	PermanentDelete bool                 `json:"permanentDelete"`
	StartedAt       time.Time            `json:"startedAt"`
	CompletedAt     time.Time            `json:"completedAt"`
	SucceededCount  int                  `json:"succeededCount"`
	FailedCount     int                  `json:"failedCount"`
	SkippedCount    int                  `json:"skippedCount"`
	EstimatedBytes  int64                `json:"estimatedBytes"`
	Cancelled       bool                 `json:"cancelled"`
	Outcomes        []CleanupItemOutcome `json:"outcomes"`
	VolumeAfter     *VolumeInfo          `json:"volumeAfter,omitempty"`
	Notice          string               `json:"notice"`
}

// DuplicateFile represents one member of a verified duplicate group.
type DuplicateFile struct {
	Path          string       `json:"path"`
	Name          string       `json:"name"`
	ParentDir     string       `json:"parentDir"`
	LogicalSize   int64        `json:"logicalSize"`
	AllocatedSize int64        `json:"allocatedSize"`
	ModTime       time.Time    `json:"modTime"`
	Identity      FileIdentity `json:"identity"`
}

// DuplicateGroup holds exact byte-verified duplicate files.
type DuplicateGroup struct {
	GroupID        string          `json:"groupId"`
	SHA256         string          `json:"sha256"`
	LogicalSize    int64           `json:"logicalSize"`
	AllocatedSize  int64           `json:"allocatedSize"`
	ReclaimableEst int64           `json:"reclaimableEstimate"`
	Files          []DuplicateFile `json:"files"`
}

// DuplicateScanResult summarizes a duplicate scan run.
type DuplicateScanResult struct {
	ScanID           string           `json:"scanId"`
	Roots            []string         `json:"roots"`
	MinSizeBytes     int64            `json:"minSizeBytes"`
	Groups           []DuplicateGroup `json:"groups"`
	TotalDuplicates  int              `json:"totalDuplicates"`
	ReclaimableEst   int64            `json:"reclaimableEstimate"`
	HardLinksSkipped int              `json:"hardLinksSkipped"`
	CloudSkipped     int              `json:"cloudSkipped"`
	PermissionErrors int              `json:"permissionErrors"`
	Cancelled        bool             `json:"cancelled"`
	DurationMs       int64            `json:"durationMs"`
}

// AppInfo describes an installed macOS application bundle.
type AppInfo struct {
	Name         string    `json:"name"`
	BundleID     string    `json:"bundleId"`
	Version      string    `json:"version"`
	Path         string    `json:"path"`
	Architecture string    `json:"architecture"`
	BundleSize   int64     `json:"bundleSize"`
	CacheSize    int64     `json:"cacheSize"`
	SupportSize  int64     `json:"supportSize"`
	ModTime      time.Time `json:"modTime"`
	IsRunning    bool      `json:"isRunning"`
	CachePaths   []string  `json:"cachePaths,omitempty"`
	SupportPaths []string  `json:"supportPaths,omitempty"`
}

// DevComponent summarizes a reclaimable or informational item for a dev tool.
type DevComponent struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"` // sdk, ndk, emulator, cache, simulator, volume, model, archive
	Path       string    `json:"path"`
	SizeBytes  int64     `json:"sizeBytes"`
	Risk       RiskLevel `json:"risk"`
	InUse      bool      `json:"inUse"`
	UsedBy     []string  `json:"usedBy,omitempty"`
	Note       string    `json:"note,omitempty"`
	ActionHint string    `json:"actionHint,omitempty"`
}

// DevToolInfo describes a detected local development toolchain.
type DevToolInfo struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Detected   bool           `json:"detected"`
	RootPath   string         `json:"rootPath,omitempty"`
	Version    string         `json:"version,omitempty"`
	TotalBytes int64          `json:"totalBytes"`
	Components []DevComponent `json:"components,omitempty"`
	Notes      string         `json:"notes,omitempty"`
}

// AndroidProjectRef tracks Flutter/Android NDK usage resolved from projects.
type AndroidProjectRef struct {
	ProjectPath      string   `json:"projectPath"`
	ProjectType      string   `json:"projectType"` // android, flutter
	NDKVersions      []string `json:"ndkVersions,omitempty"`
	CompileSDK       string   `json:"compileSdk,omitempty"`
	ResolutionStatus string   `json:"resolutionStatus"` // confirmed, unresolved, mixed
	Details          string   `json:"details,omitempty"`
}

// TrashInfo summarizes the user's macOS Trash folder (read-only).
type TrashInfo struct {
	Path       string      `json:"path"`
	Accessible bool        `json:"accessible"`
	AccessNote string      `json:"accessNote,omitempty"`
	TotalBytes int64       `json:"totalBytes"`
	ItemCount  int64       `json:"itemCount"`
	Items      []FileEntry `json:"items"`
}

// ScanHistoryRecord is the minimal persisted summary of a scan.
type ScanHistoryRecord struct {
	ID             string           `json:"id"`
	Mode           ScanMode         `json:"mode"`
	StartedAt      time.Time        `json:"startedAt"`
	DurationMs     int64            `json:"durationMs"`
	TotalFiles     int64            `json:"totalFiles"`
	LogicalBytes   int64            `json:"logicalBytes"`
	AllocatedBytes int64            `json:"allocatedBytes"`
	ReclaimableEst int64            `json:"reclaimableEstimate"`
	Completeness   string           `json:"completeness"`
	PermissionErrs int              `json:"permissionErrors"`
	CategoryTotals map[string]int64 `json:"categoryTotals"`
}

// CleanupHistoryRecord stores persisted summary and outcomes of a cleanup run.
type CleanupHistoryRecord struct {
	ID              string               `json:"id"`
	PlanID          string               `json:"planId"`
	ExecutedAt      time.Time            `json:"executedAt"`
	DryRun          bool                 `json:"dryRun"`
	PermanentDelete bool                 `json:"permanentDelete"`
	SucceededCount  int                  `json:"succeededCount"`
	FailedCount     int                  `json:"failedCount"`
	SkippedCount    int                  `json:"skippedCount"`
	EstimatedBytes  int64                `json:"estimatedBytes"`
	Outcomes        []CleanupItemOutcome `json:"outcomes"`
}

// AppConfig holds user-editable preferences. Fundamental security protections cannot be disabled.
type AppConfig struct {
	Theme                string   `json:"theme"` // system, light, dark
	DefaultScanDepth     int      `json:"defaultScanDepth"`
	ScanConcurrency      int      `json:"scanConcurrency"`
	MinLargeFileBytes    int64    `json:"minLargeFileBytes"`
	MinDuplicateBytes    int64    `json:"minDuplicateBytes"`
	ExcludedPaths        []string `json:"excludedPaths"`
	ShowDeveloperTools   bool     `json:"showDeveloperTools"`
	HistoryRetentionDays int      `json:"historyRetentionDays"`
	RequireConfirmDialog bool     `json:"requireConfirmDialog"`
	EnabledModules       []string `json:"enabledModules"`
	ProjectScanDirs      []string `json:"projectScanDirs"`
}

// CategoryDef defines metadata for a built-in or user-defined storage category.
type CategoryDef struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Color       string `json:"color"`
	Description string `json:"description,omitempty"`
	Custom      bool   `json:"custom,omitempty"`
}

// CategoryOverrides stores user-personal category & extension customizations.
// Stored separately from built-in defaults so updates never overwrite user changes.
type CategoryOverrides struct {
	SchemaVersion    int               `json:"schema_version"`
	CustomCategories []CategoryDef     `json:"custom_categories,omitempty"`
	ExtensionMap     map[string]string `json:"extension_map,omitempty"` // ".ext" -> category_id
	RemovedDefaults  []string          `json:"removed_defaults,omitempty"`
}

// CategoryConfigSnapshot exposes the merged category registry to the frontend UI.
type CategoryConfigSnapshot struct {
	ConfigPath string            `json:"configPath"`
	Categories []CategoryDef     `json:"categories"`
	Extensions map[string]string `json:"extensions"`
	Overrides  CategoryOverrides `json:"overrides"`
	Warning    string            `json:"warning,omitempty"`
}

// AppMeta exposes static version and privacy metadata.
type AppMeta struct {
	Name         string `json:"name"`
	Tagline      string `json:"tagline"`
	Version      string `json:"version"`
	PrivacyNote  string `json:"privacyNote"`
	OSVersion    string `json:"osVersion"`
	Arch         string `json:"arch"`
	ConfigPath   string `json:"configPath"`
	DatabasePath string `json:"databasePath"`
	HasDevTools  bool   `json:"hasDevTools"`
}
