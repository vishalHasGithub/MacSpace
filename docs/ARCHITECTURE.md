# MacSpace — System Architecture

## 1. High-Level Architecture

MacSpace is a single-process desktop application built with Go and Wails, rendering its UI in macOS's native `WKWebView` with zero external servers, cloud services, or runtime developer tools.

```
┌─────────────────────────────────────────────────────────────┐
│                    macOS WebKit UI (Frontend)               │
│   HTML5 / CSS3 / Vanilla JS / Local SVG Icons (embed.FS)    │
└──────────────────────────────┬──────────────────────────────┘
                               │ Typed Wails IPC Bridge
                               │ (No generic shell / delete APIs)
┌──────────────────────────────▼──────────────────────────────┐
│                   App Service Layer (app.go)                │
│  Orchestrates DTOs, scan lifecycle, contexts, UI events     │
└──┬──────────┬───────────┬──────────┬───────────┬───────────┘
   │          │           │          │           │
┌──▼───┐ ┌────▼────┐ ┌────▼────┐ ┌───▼────┐ ┌────▼──────┐
│Scan  │ │Categorize│ │Rules &  │ │Dupes & │ │Cleanup    │
│Engine│ │& Analyze │ │App Mgr  │ │Large   │ │Executor   │
└──┬───┘ └────┬────┘ └────┬────┘ └───┬────┘ └────┬──────┘
   │          │           │          │           │
   │          │           │          │     ┌─────▼──────────┐
   │          │           │          │     │Security        │
   │          │           │          │     │Validator (Gate)│
   │          │           │          │     └─────┬──────────┘
   │          │           │          │           │
┌──▼──────────▼───────────▼──────────▼───────────▼───────────┐
│      Filesystem & Platform Abstraction (internal/platform) │
│    macOS darwin/ (statfs, lstat, dev/ino, NSFileManager)   │
└──────────────────────────────┬──────────────────────────────┘
                               │
                     ┌─────────▼──────────┐
                     │  Local SQLite DB   │
                     │  & JSON Config     │
                     └────────────────────┘
```

## 2. Technology Stack & Framework Decision

### Observed Local Environment (Phase 0)
- **macOS:** 27.3 (`26C62`), Apple M2 (`arm64`)
- **Go:** `go1.26.3 darwin/arm64` (`CGO_ENABLED=1`)
- **Xcode:** 27.3 (`27C47`), macOS SDK 27.3, Apple clang 21.0.0
- **Git:** 2.54.0, **SQLite CLI:** 3.54.0, **Homebrew:** 7.0.21
- **Node.js / npm:** Not installed
- **Wails CLI:** Not installed

### Wails Version Decision (Approval Required Before Phase 1)

| Option | Pros | Considerations | Recommendation |
|---|---|---|---|
| **Wails v3 (`v3.0.0+`)** | Current major stable release; explicitly built for Go 1.26+; native multi-window, menu, tray, and service architecture; faster IPC bridge; active development. | Slightly different project layout/config than v2 (`Taskfile.yml` / `wails3` CLI instead of `wails.json`); verify macOS 13 deployment target & vanilla JS template compatibility without Node.js. | **Recommended** — best alignment with Go 1.26.3 and macOS 27.3 SDK. |
| **Wails v2 (latest stable)** | Very mature single-window model; matches `wails.json` layout directly; supports pure HTML/JS with empty `frontend:build`. | Legacy maintenance track; must verify clean compilation against Go 1.26.3 and Xcode 27.3 / macOS SDK 27.3. | Viable fallback if v3 introduces unexpected friction. |

### Zero-Node Frontend Strategy
Because the UI uses **pure HTML5, CSS3, and Vanilla JavaScript** with locally bundled SVG icons, no bundler (Vite/Webpack) or Node.js runtime is strictly required. Static assets under `frontend/` can be embedded directly with Go's `//go:embed`. (Verify during Phase 1 Wails initialization whether the selected Wails CLI's binding generator has any optional Node requirement; if not, keep Node.js out of the toolchain.)

### SQLite Driver Decision (Deferred to Phase 7)
- `modernc.org/sqlite@v1.25.0` is already present in `GOMODCACHE`, though that version is old relative to Go 1.26.3.
- At Phase 7, compare upgrading pure-Go `modernc.org/sqlite` vs CGO-backed `github.com/mattn/go-sqlite3` (linking system SQLite via Xcode/clang, already available via `CGO_ENABLED=1`) or `zombiezen.com/go/sqlite`, optimizing for binary size, universal build simplicity, and macOS 13+ compatibility.

## 3. Core Subsystems

- **`internal/models`** — Shared domain types (VolumeInfo, FileEntry, DirNode, ScanStats, ScanCoverage, CategoryTotals, Rule, CleanupPlan, CleanupItem, CleanupResult, RiskLevel).
- **`internal/platform/darwin`** — macOS-specific primitives behind clean interfaces:
  - Volume metrics (`unix.Statfs` for total/free/available blocks and mount IDs).
  - APFS-aware file metadata (`lstat` for `Dev`, `Ino`, `Nlink`, `Size`, `Blocks * 512`, `Mode`, `Flags` such as `SF_DATALESS` for cloud placeholders).
  - Universal Trash operation (Phase 5+: Cocoa/Foundation `NSFileManager trashItemAtURL:resultingItemURL:error:` via minimal cgo/Objective-C bridge, with `osascript` fallback only if needed — prefer native API).
  - Reveal in Finder (`open -R` with strictly validated path and no shell interpolation).
  - Running application detection (macOS workspace / process inspection).
- **`internal/filesystem`** — Safe traversal utilities, inode deduplication set (hard links), mount-boundary enforcement (`Dev` matching), symlink rejection, iCloud placeholder detection (`SF_DATALESS` / `UF_COMPRESSED` care), and exclusion matching.
- **`internal/scanner`** — Read-only scanning engine supporting Quick, Deep, and Custom Directory scans; bounded worker pool (configurable concurrency); `context.Context` cancellation; throttled progress event snapshots; streaming/batched aggregation to bound memory; permission error recording.
- **`internal/categorizer`** — Rule- and metadata-driven categorization combining path prefix, bundle context, extension, and app rules.
- **`internal/applications`** — Installed `.app` bundle discovery (`/Applications`, `~/Applications`, etc.), `Info.plist` parsing (pure Go XML/binary plist decoding), bundle ID, version, arch, cache/support mapping, running status.
- **`internal/analyzer`** — Higher-level insights (large file thresholds, downloads/installers, developer tool detection, Android/Flutter `flutter.ndkVersion` analysis in Phase 6).
- **`internal/rules`** — Strict JSON rule loader, schema validator, version/macOS range check, trusted Go handler registry (no shell execution).
- **`internal/duplicates`** — Staged exact duplicate detector: size grouping → partial head/tail hash → full SHA-256 → byte verification, excluding hard links and cloud placeholders.
- **`internal/security`** — Centralized fail-closed validation gate for every cleanup and Finder operation (canonical path, allowed root, traversal, symlink escape, mount ID, protected path list, TOCTOU identity revalidation via `(Dev, Ino, Size, Mtime)`).
- **`internal/cleanup`** — Immutable `CleanupPlan` builder, dry-run executor, post-confirmation revalidation, Trash-first execution, per-item audit outcomes, cancellation between items.
- **`internal/database` & `internal/history`** — SQLite schema migrations, scan history, cleanup history, preferences, reset/clear APIs.
- **`internal/config`** — JSON configuration loader with safe defaults and hard guardrails preventing disabling core security checks.

## 4. Directory Layout

```
MacSpace/
├── main.go                 # Entry point, Wails bootstrap, embed.FS
├── app.go                  # Service layer exposed to frontend IPC
├── go.mod / go.sum
├── AGENTS.md / README.md / .gitignore
├── docs/                   # PRD, architecture, security, threats, rules, tests, plan, progress
├── internal/
│   ├── models/
│   ├── platform/darwin/
│   ├── filesystem/
│   ├── scanner/
│   ├── categorizer/
│   ├── applications/
│   ├── analyzer/
│   ├── rules/
│   ├── duplicates/
│   ├── security/
│   ├── cleanup/
│   ├── history/
│   ├── database/
│   └── config/
├── frontend/
│   ├── index.html
│   ├── src/{css,js,components,pages}/
│   └── assets/icons/       # Locally bundled SVG icons
├── resources/rules/        # Embedded JSON cleanup rule definitions
├── tests/{fixtures,integration,security}/
└── build/                  # App icon, Info.plist, packaging metadata
```

*(If Wails v3 is approved, `wails3` build config such as `Taskfile.yml` and `build/darwin/` will be added in Phase 1; if Wails v2 is chosen, `wails.json` will be used.)*

## 5. Concurrency & Memory Model

- Directory scanning uses a bounded worker pool defaulting to a conservative count (e.g., `min(runtime.NumCPU(), 4)`) to avoid saturating SSD I/O or UI responsiveness.
- Progress events are emitted at a throttled interval (e.g., 100–250 ms) rather than per file.
- Full-file listings are not held unbounded in memory during deep scans: top-N heaps track largest files/directories, category counters accumulate inline, and paginated queries serve explorer views.
- Duplicate hashing reads files in fixed-size buffers (e.g., 4–64 KB partial, streaming 1 MB chunks for SHA-256) and never loads full files into RAM.
- All long-running operations accept a `context.Context` for immediate cancellation.

## 6. APFS & macOS Filesystem Accuracy

- **Logical size vs allocated size:** Report both `st_size` (logical) and `st_blocks * 512` (allocated disk blocks). Clearly explain sparse files where allocated < logical.
- **Hard links:** Track `(st_dev, st_ino)` for files with `st_nlink > 1` within a scan so shared inodes are counted once and never reported as independent duplicates.
- **Clones & Snapshots:** APFS copy-on-write clones and local Time Machine snapshots share physical blocks; deleting one file may not immediately free `st_blocks * 512` bytes. Label reclaimable space as an **estimate**.
- **Container capacity:** On macOS, `/` (sealed system) and `/System/Volumes/Data` share the same APFS container. Report container/Data volume capacity without double-counting mounted system volumes.
- **Cloud placeholders:** Detect dataless files (`SF_DATALESS` flag on Darwin `stat.Flags`) and avoid opening/reading them so macOS does not trigger iCloud/cloud downloads.
- **Universal builds:** Support targeting `MACOSX_DEPLOYMENT_TARGET=13.0` for `arm64` and `amd64` (subject to framework verification in Phase 8).
