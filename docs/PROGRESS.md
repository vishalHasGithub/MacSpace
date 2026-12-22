# MacSpace — Persistent Progress Log

> Always read this file together with `AGENTS.md` when starting a session.

## Current Status

**Phases 0–8 — Complete (Built, Race-Tested, Ad-Hoc Signed, Packaged as `.app` + `.dmg`)**

All infrastructure and tooling are **100% free, open-source, offline, and local** — zero paid APIs, cloud servers, subscriptions, CDNs, Node.js/npm, or paid Apple Developer membership used.

## Verified Local Environment (2026-12-21)

| Tool / Spec | Status | Detail |
|---|---|---|
| macOS | Installed | `27.3` (Build `26C62`) |
| Architecture / CPU | Verified | `arm64` — Apple M2 |
| Disk Space (`/System/Volumes/Data`) | Verified | `228Gi` APFS container, `162Gi` used, `39Gi` available (`81%`) |
| Go | Installed | `go1.26.3 darwin/arm64`, `CGO_ENABLED=1` |
| Wails v3 | Installed | `v3.0.0` (MIT, free) — bundled JS runtime (`-b`), zero Node.js required |
| SQLite Driver | Installed | `github.com/mattn/go-sqlite3 v1.14.55` (MIT, links macOS built-in SQLite3) |
| Xcode & CLT | Installed | Xcode `27.3` (`27C47`), macOS SDK `27.3`, Apple clang `21.0.0` |
| Git | Installed | `2.54.0` |

## Completed Phases

- [x] **Phase 0:** Environment audit, `AGENTS.md`, `README.md`, `.gitignore`, PRD, Architecture, Security Policy, Threat Model, Cleanup Rules spec, Test Plan, Development Plan, Progress log, `git init`.
- [x] **Phase 1:** Wails v3 app skeleton (`main.go`, `app.go`), bundled JS bindings (`frontend/bindings/`), `internal/models`, `internal/platform/darwin` (`unix.Statfs`, `lstat`, `SF_DATALESS`), `internal/filesystem`, `internal/scanner`, native macOS UI with Light/Dark/System themes, local SVG icons, strict CSP.
- [x] **Phase 2:** `internal/categorizer`, Storage Explorer drill-down, Large Files Finder, scan coverage reporting, category breakdown bars & top directories.
- [x] **Phase 3:** `internal/rules` strict JSON loader (`DisallowUnknownFields`, trusted handler registry, zero shell execution), 15 embedded JSON rules under `resources/rules/`, risk classifications, read-only recommendations.
- [x] **Phase 4:** `internal/duplicates` 4-stage pipeline (size → partial hash → SHA-256 → byte verify), hard-link & cloud-placeholder skipping, Downloads & installer manager, Finder reveal integration.
- [x] **Phase 5:** `internal/security.Validator` centralized fail-closed gate, `internal/cleanup` immutable server-side `CleanupPlan` (frontend sends candidate IDs only), dry-run toggle, native macOS Trash (`NSFileManager`), permanent deletion disabled by default behind separate confirmation, race-condition & security tests passing under `-race`.
- [x] **Phase 6:** `internal/applications` (`Info.plist`, Mach-O arch, running status, bundle/cache/support separation) and `internal/analyzer` (Android SDK/NDK/AVDs, Flutter/Android Gradle `ndkVersion` & `flutter.ndkVersion` analysis, Xcode, Gradle, Maven, Go, npm, Yarn, pnpm, pip, Homebrew, Docker volumes protected, Ollama, JetBrains, VS Code) + read-only Trash inspector.
- [x] **Phase 7:** `internal/database` SQLite versioned migrations & history persistence, `internal/config` sanitized JSON settings (security guardrails non-disableable), history clear & full DB reset.
- [x] **Release `v1.0.2` (All Deferred Polish Items):**
  - Added **Settings** folder pickers for `Excluded Directories` and `Project Scan Directories`.
  - Added **Scan Comparison** (*Latest vs Previous* category delta table) and **expandable per-item cleanup outcome drawer** in Cleanup History.
  - Added **duplicate installer detection** (`IsDuplicateGroup`) + inline `Duplicate?` badge & filter in Downloads.
  - Added safe Trash-first **App Uninstaller** (`CreateAppUninstallPlan` — refuses running apps, MacSpace itself, and system apps; optional cache toggle; Dry Run default ON) and **Developer Tools** review/clean buttons + strictly allowlisted shell-free CLI maintenance actions (`brew cleanup --prune=all`, `xcrun simctl delete unavailable`, `go clean -modcache`).
  - Added `internal/applications/applications_test.go`, `internal/config/config_test.go`, `internal/cleanup/cleanup_test.go`, and `internal/scanner/scanner_bench_test.go` (`BenchmarkScanSyntheticTree-8` on Apple M2: `5,797,640 ns/op`, `5,143,595 B/op`, `47,614 allocs/op` for 500 synthetic files).
  - Updated `build/package_macos.sh` to prefer `diskutil image create` (with `hdiutil` fallback), added `docs/HOMEBREW_CASK.md`, bumped version to `1.0.2`, and tagged/pushed `v1.0.2`.
- [x] **Release `v1.0.1`:** Bumped version (`config.go`, `Info.plist`, `package_macos.sh`), including Space Map treemap non-clipping 3-tier fix, hardened 3-stage verification pipeline, Node.js 24 GitHub Actions, and community docs (`README.md`, `CONTRIBUTING.md`, `CONTRIBUTORS.md`). Tagged and pushed `v1.0.1` to trigger automated Universal DMG release.
- [x] **Space Map (Treemap) Readability Fix:** Redesigned treemap into a non-clipping 3-tier layout (top 2 tall primary tiles, up to 3 wide secondary tiles >= 3.5% share, and compact clickable pill chips for smaller categories) plus a live hover/focus readout bar showing full category name, size, `%`, and file count. Fixed vertical and horizontal text clipping on narrow tiles. Rebuilt `MacSpace.app` (`10M`) and `MacSpace-1.0.0-arm64.dmg` (`4.8M`).
- [x] **Zero-Cost Distribution Setup:** Chose \$0 GitHub Releases distribution (no paid Apple Developer Program / no App Sandbox restrictions). Added `LICENSE` (MIT), `docs/RELEASING.md` (checksum verification, honest Gatekeeper **Open Anyway** instructions, build-from-source, uninstall), `.github/workflows/release.yml` (free public-repo Universal `arm64` + `amd64` build + DMG + checksums on tag push), and SHA-256 generation in `build/package_macos.sh` + `build/bin/SHA256SUMS.txt`.
- [x] **Sparse File & Docker VM Accuracy Fix:** Switched `Large Files` threshold/ranking/sorting/display and `Downloads` sorting/display from apparent `logicalSize` to real on-disk `allocatedSize` (preventing sparse VM images like Docker `Docker.raw` at `245 GB` logical / `2.22 GB` on disk from misleading users). Added `Sparse` badges + tooltips across Large Files, Storage Explorer, Downloads, Duplicates, and Chapter 3 of the Storage Storyline, and classified Docker/UTM/Parallels/VMware container VM disks as `virtual_machines` instead of generic `containers`. Verified with `go test -race ./...`; rebuilt `MacSpace.app` (`10M`) and `MacSpace-1.0.0-arm64.dmg` (`4.8M`).
- [x] **Scoped Tab Loader Pass:** Added animated spinner + shimmering skeleton loader strictly inside the main `#content` area during tab switches (`Smart Scan`, `Applications`, `Developer Tools`, `Trash`, `History`, `Settings`), in-page Refresh/Rescan buttons, and Duplicate scans — keeping the sidebar and topbar responsive, with stale-response protection (`navSeq`) for rapid tab switching. Rebuilt `MacSpace.app` (`10M`) and `MacSpace-1.0.0-arm64.dmg` (`4.8M`).
- [x] **Configurable Category & Extension Registry (Backward Compatible):** Separated built-in defaults into `internal/categorizer/default_categories.json` (`//go:embed`) and user overrides into `~/Library/Application Support/MacSpace/categories.json` (`schema_version: 1`, atomic writes, `0600`). Supports adding custom categories, remapping/adding extensions, resetting individual overrides or all to defaults, legacy flat-map (`{".ext":"cat"}`) backward compatibility, placeholder preservation of unknown/future category IDs, non-destructive warning fallback on corrupt JSON, and safety-critical location protection. Added **File Types & Categories** editor in Settings + dynamic color sync across charts. Rebuilt `MacSpace.app` (`10M`) and `MacSpace-1.0.0-arm64.dmg` (`4.8M`).
- [x] **Multi-Audience Categorization Pass:** Researched real-world macOS storage types across photographers, video editors, musicians, graphic/UI designers, 3D/CAD engineers, students, gamers, AI/ML users, data researchers, and home users. Expanded `internal/models` and `internal/categorizer` from 19 → **28 categories** (adding `ebooks`, `design_creative`, `models_3d`, `fonts`, `games`, `backups`, `ai_models`, `databases_data`, `mail_messages`), added macOS hidden-hog detection (`MobileSync/Backup`, `Adobe/Common/Media Cache`, `Steam`/`Epic`, `Lightroom`, `Final Cut`, `Logic Pro`, `Ollama`/`HuggingFace`, `~/Library/Audio`, `~/Library/Fonts`), added 23-case `categorizer_test.go`, updated `rules.go` valid categories, added distinct palette colors in `utils.js`, and added automatic **Mac User Storage Profile** detection & tailored advice inside the Storage Storyline. Rebuilt `MacSpace.app` (`10M`) and `MacSpace-1.0.0-arm64.dmg` (`4.8M`).
- [x] **UI Polish Pass (Animations, Graphs, Widgets & Storyline):** Added pure-SVG interactive Donut Chart (hover readout + click navigation), Space Map Treemap, APFS Logical vs Allocated comparison meter, animated semicircular Arc Gauges, ranked Top Directories bars (scaled relative to #1 item), Scan History Trend area sparkline (Overview + History), interactive 3-chapter **Storage Storyline** with Play/Pause auto-tour and pre-scan 3-step onboarding, staggered CSS animations respecting `prefers-reduced-motion`, fixed invisible theme-toggle icon, and showed both rule-verified Low Risk and total detected caches. Rebuilt `MacSpace.app` (10M) and `MacSpace-1.0.0-arm64.dmg`.

## Actual Verification Outputs (2026-12-21)

- `wails3 generate bindings -b -d frontend/bindings .`: **0 warnings**, `256 Packages, 1 Service, 27 Methods, 3 Enums, 27 Models`.
- `go vet ./...`: **exit 0** (clean).
- `go test -race ./...`: **exit 0** — all test packages passed:
  - `internal/analyzer` (1.398s)
  - `internal/database` (1.130s)
  - `internal/duplicates` (1.112s)
  - `internal/filesystem` (1.111s)
  - `internal/platform/darwin` (1.385s)
  - `internal/rules` (1.402s)
  - `internal/scanner` (1.139s)
  - `tests/security` (1.444s) — includes protected path blocking, symlink escape, TOCTOU file replacement, immutable plan/dry-run/double-confirmation, and concurrent race safety.
- `codesign --verify --deep --strict build/bin/MacSpace.app`: **exit 0** (valid ad-hoc signature).
- Built binary: `build/bin/MacSpace.app/Contents/MacOS/MacSpace` (`10M`, `Mach-O 64-bit executable arm64`).
- Built installer: `build/bin/MacSpace-1.0.0-arm64.dmg` (created via built-in `hdiutil`).

## Known Limitations & Follow-Ups

- Local ad-hoc signature triggers macOS Gatekeeper warning if shared publicly; optional paid Apple Developer ID signing/notarization is documented in `README.md` (not purchased or required for local use).
- Intel (`amd64`) / Universal binary (`lipo`) build was not cross-compiled in this pass (`arm64` host binary built and verified).
- Performance benchmark suite (`-bench -benchmem` on 50k–100k synthetic files) and UI smoke launch test should be run interactively on your Mac before relying on performance metrics.
- `diskutil image create` is recommended on macOS 27+ as `hdiutil create` emitted a deprecation warning (still succeeded).
- `govulncheck` and `golangci-lint` are not installed locally; install only if you want additional static/vulnerability scans later.
