# MacSpace

**Understand. Review. Reclaim.**

A lightweight, **100% offline, zero-cost, privacy-first** macOS desktop application built with Go, Wails v3, native macOS WebKit, HTML5/CSS3/Vanilla JS, and SQLite.

## Zero-Cost & Privacy Guarantees

- **Completely free & open-source stack:** Go, Wails v3 (MIT), `mattn/go-sqlite3` (MIT + public-domain SQLite), pure HTML5/CSS3/Vanilla JS, and built-in macOS frameworks (`Foundation`, `AppKit`, `WKWebView`).
- **No paid infrastructure:** Zero cloud servers, zero APIs, zero accounts, zero subscriptions, zero telemetry, zero external CDNs, zero Node.js/npm required at build or runtime, and no paid Apple Developer membership required for local builds.
- **No sudo/admin privileges** required for normal operations.

## Features Implemented

- **Overview Dashboard:** Real APFS volume capacity (`unix.Statfs` with root/Data container deduplication), used/available/estimated reclaimable storage, category stacked bar, top directories, Quick Scan, Deep Scan, and custom folder scan.
- **Smart Scan:** 15 strictly validated declarative JSON cleanup rules (`resources/rules/`) covering Chrome, Safari, Firefox, Edge, Teams, Zoom, Slack, Discord, Spotify, WhatsApp, Telegram, Adobe, Office, Homebrew, and user logs. Zero shell commands allowed in rules; running-app checks; risk tiers (`LOW_RISK`, `REVIEW_REQUIRED`, `PROTECTED`, `UNKNOWN`).
- **Storage Explorer:** Directory breakdown distinguishing logical (`st_size`) vs allocated (`st_blocks * 512`) disk space, plus scan coverage limitations and optional Full Disk Access guidance.
- **Large Files Finder:** Thresholds (100 MB, 500 MB, 1 GB, 5 GB), search, sort, Reveal in Finder, manual selection only.
- **Duplicate Files Finder:** 4-stage exact duplicate pipeline (size → partial hash → full SHA-256 → byte-by-byte confirmation), skips hard links and `SF_DATALESS` cloud placeholders, enforces retaining at least one copy per group.
- **Applications Manager:** Discovers installed `.app` bundles, decodes `Info.plist`, inspects Mach-O architecture (`arm64` / `x86_64` / Universal), separates bundle vs cache vs support sizes, reports running status.
- **Downloads Manager:** Categorizes DMG, PKG, ZIP, TAR, downloaded `.app` bundles, documents, and media with type/age/search filters.
- **Trash Inspector:** Read-only `~/.Trash` view (never auto-empties Trash).
- **Developer Tools (hidden by default):** Auto-detects Android SDK/NDK/AVDs, Flutter/Android Gradle `ndkVersion` / `flutter.ndkVersion` dependencies, Xcode, Gradle, Maven, Go, npm, Yarn, pnpm, pip, Homebrew, Docker (volumes protected), Ollama, JetBrains, and VS Code.
- **Safe Cleanup Engine:** Centralized fail-closed `internal/security.Validator` (protected path denylist, symlink escape blocking, mount boundary check, TOCTOU identity revalidation), immutable server-side `CleanupPlan` (frontend sends candidate IDs only, never raw paths), Dry Run toggle, native macOS Trash (`NSFileManager`), permanent delete disabled by default behind separate explicit confirmation.
- **Local History & Settings:** SQLite persistence with versioned migrations, Light/Dark/System themes, concurrency/threshold/retention settings, clear history, and full DB reset.

## Building & Packaging (macOS 13+)

```bash
# Regenerate bundled Wails JS bindings (no Node.js required)
wails3 generate bindings -b -d frontend/bindings .

# Run tests with race detector
go vet ./...
go test -race ./...

# Build MacSpace.app and DMG installer (free ad-hoc signing + built-in hdiutil)
sh build/package_macos.sh
```

Outputs:
- `build/bin/MacSpace.app`
- `build/bin/MacSpace-1.0.0-arm64.dmg`

### Install / Uninstall

- **Install:** Open `MacSpace-1.0.0-arm64.dmg` and drag `MacSpace.app` into `/Applications`.
- **Optional Intel / Universal build:** Build `GOARCH=amd64` and `GOARCH=arm64` and combine with `lipo -create` if an Intel Mac target is needed.
- **Optional Developer ID signing / notarization:** Only needed for public distribution to suppress Gatekeeper warnings. Requires an Apple Developer ID certificate (`codesign --options runtime` + `xcrun notarytool`). Never bypass Gatekeeper protections.
- **Uninstall:** Drag `/Applications/MacSpace.app` to Trash and optionally delete `~/Library/Application Support/MacSpace` (local config and SQLite history).

## Documentation

- [AGENTS.md](AGENTS.md) — Persistent AI instructions & safety rules
- [docs/PRODUCT_REQUIREMENTS.md](docs/PRODUCT_REQUIREMENTS.md)
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- [docs/SECURITY_POLICY.md](docs/SECURITY_POLICY.md)
- [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md)
- [docs/CLEANUP_RULES.md](docs/CLEANUP_RULES.md)
- [docs/TEST_PLAN.md](docs/TEST_PLAN.md)
- [docs/DEVELOPMENT_PLAN.md](docs/DEVELOPMENT_PLAN.md)
- [docs/PROGRESS.md](docs/PROGRESS.md)
