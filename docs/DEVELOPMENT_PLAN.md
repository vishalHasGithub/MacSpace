# MacSpace — Development Roadmap

## Phase Overview

| Phase | Title | Status | Gate / Destructive Capability |
|---|---|---|---|
| **0** | Environment and Architecture | **Complete (awaiting approval)** | None — docs & env audit only |
| **1** | Working Desktop Application | Pending approval | Read-only (no cleanup/deletion) |
| **2** | Storage Analysis | Pending | Read-only |
| **3** | Smart Recommendations | Pending | Read-only (recommendations only) |
| **4** | Duplicate and Download Management | Pending | Read-only + manual Finder reveal |
| **5** | Safe Cleanup Engine | Pending | Trash-first cleanup enabled **only after security tests & explicit approval** |
| **6** | Application-Specific & Developer Modules | Pending | Validated app & SDK/NDK tooling |
| **7** | History, Settings & Optimization | Pending | SQLite persistence & benchmarks |
| **8** | Packaging & Distribution | Pending | Universal `.app` & `.dmg` |

---

## Detailed Phase 1 Implementation Plan (Proposed)

**Goal:** Deliver a working, read-only native macOS desktop application (`MacSpace.app`) with real disk info, directory scanning, progress/cancellation, Light/Dark/System themes, and clean sidebar navigation.

### Prerequisites Requiring Approval Before Phase 1
1. **Select Wails version:** Recommend **Wails v3 (`v3.0.0+`)** for native Go 1.26.3 and macOS 27.3 compatibility (or **Wails v2** if you prefer `wails.json` layout).
2. **Install Wails CLI** (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0` or v2 equivalent) — free, open-source Go dependency.
   - *Note on Node.js:* Pure HTML5/CSS3/Vanilla JS requires **no Node.js** at build time if Wails uses static `embed.FS` assets directly. We will verify this during Phase 1 setup before asking to install Node.js (if needed at all).
3. **Optional dev tools (deferred unless requested):** `govulncheck`, `golangci-lint`.

### Phase 1 Deliverables
1. Initialize Go module (`go.mod`) and Wails project skeleton (`main.go`, `app.go`, build config).
2. Implement `internal/models`: `VolumeInfo`, `ScanProgress`, `ScanSummary`, `DirStat`, `CoverageIssue`.
3. Implement `internal/platform/darwin`: real APFS/volume stats via `unix.Statfs` (root vs Data volume deduplication) and `lstat` metadata (`Size`, `Blocks * 512`, `Dev`, `Ino`, `Nlink`, `Flags`).
4. Implement `internal/filesystem`: safe traversal helpers (no symlink following, mount-boundary check, hard-link inode dedup, `SF_DATALESS` placeholder skip, default exclusions).
5. Implement `internal/scanner`: read-only Quick Scan (known safe user locations) & user-selected directory scan with bounded concurrency, `context.Context` cancellation, throttled progress events, and recorded permission errors.
6. Build native-style frontend (`frontend/`):
   - Locally bundled SVG icon set (no emojis, no CDNs).
   - Strict CSP meta tag (`default-src 'self'`).
   - Light / Dark / System theme support via CSS variables & `prefers-color-scheme`.
   - Complete sidebar navigation skeleton (Overview, Smart Scan, Storage Explorer, Large Files, Duplicate Files, Applications, Downloads, Trash, Cleanup History, Settings; Developer Tools hidden by default).
   - Working **Overview** page showing real disk capacity, used, available, scan trigger, live progress, cancellation, and top scanned directories.
   - Working placeholder empty states on future-phase views clearly labeled "Coming in Phase X".
7. Unit tests for `filesystem`, `scanner`, and `platform/darwin` using `t.TempDir()` fixtures.
8. Build and launch `MacSpace.app` (read-only — zero deletion/cleanup code anywhere).

### Phase 1 Acceptance Criteria
- Launches as a standalone native macOS desktop app (`MacSpace.app`).
- No browser, Node.js runtime, or cloud server required.
- Displays actual disk capacity, used, and available space.
- Directory scanning works with live progress, cancellation, and permission error reporting.
- Zero cleanup/deletion functionality exists.
- `gofmt`, `go vet`, `go test -race ./...`, and macOS app build succeed.

---

## Subsequent Phases (Summary)

- **Phase 2 — Storage Analysis:** Full categorization engine, Storage Explorer drill-down, Large File Finder (100 MB / 500 MB / 1 GB / 5 GB), scan coverage report, local SVG/Canvas charts, bounded memory tuning.
- **Phase 3 — Smart Recommendations:** Strict JSON rule schema/loader, app detection (`Info.plist`), initial cache rules (Chrome, Safari, Firefox, Edge, Slack, Discord, Spotify, etc.), risk classifications, read-only recommendations & estimates.
- **Phase 4 — Duplicate & Download Management:** Staged duplicate detection (size → partial → SHA-256 → byte verify), Downloads & installer manager (DMG/PKG/ZIP/TAR/apps), Reveal in Finder, manual review UI.
- **Phase 5 — Safe Cleanup Engine:** `internal/security` centralized validator, immutable `CleanupPlan`, dry-run mode, confirmation dialogs, native macOS Trash API (`NSFileManager`), cleanup history, full `tests/security/` suite & race tests. **Explicit user approval gate.**
- **Phase 6 — App & Developer Modules:** Expanded app rules, Applications manager, Developer Tools detection, Android/Flutter `flutter.ndkVersion` dependency analysis, Xcode/Gradle/Maven/Go/Node/Python/Homebrew/Docker/Ollama/JetBrains/VS Code modules.
- **Phase 7 — History, Settings & Optimization:** SQLite persistence & migrations, storage trends & scan comparison, full Settings UI, CPU/memory benchmarks, accessibility polish.
- **Phase 8 — Packaging & Distribution:** App icon, bundle ID, metadata, `arm64`/`amd64`/universal builds targeting macOS 13+, `.dmg` installer, install/uninstall docs, optional code-signing & notarization instructions.
