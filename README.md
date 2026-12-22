# MacSpace

**Understand. Review. Reclaim.**

A lightweight, **100% offline, free, open-source, privacy-first** macOS desktop application to help Mac users understand what consumes storage, review unnecessary files safely, and reclaim disk space with confidence.

Built for **everyone** — everyday Mac users, students, photographers, video editors, musicians, designers, 3D/CAD engineers, gamers, AI/ML explorers, researchers, and software developers.

---

## Why MacSpace?

- **100% Offline & Private:** Zero cloud servers, zero accounts, zero telemetry, zero analytics, zero external APIs, zero external CDNs.
- **Zero Cost Forever:** MIT-licensed open-source software using Go, Wails v3, native macOS WebKit, HTML5/CSS3/Vanilla JS, and SQLite.
- **Data Safety First:** Fail-closed security validation, Trash-first cleanup (native `NSFileManager`), immutable server-side cleanup plans, dry-run enabled by default, and protected locations locked out.
- **APFS-Aware Accuracy:** Distinguishes apparent **logical size** from real **on-disk (allocated) size**, handles sparse VM images (like Docker `Docker.raw`), deduplicates hard links, skips symlinks, and never downloads iCloud placeholders.
- **No Background Daemons:** Zero `LaunchAgents`, zero cron jobs, zero login items. Closing the window exits MacSpace completely.
- **No Admin/Sudo Required:** Runs strictly under normal user privileges.

---

## Features

| View | What It Does |
|---|---|
| **Overview & Storage Storyline** | Real APFS disk capacity, animated KPI cards, interactive **Donut Chart**, **Space Map Treemap**, **APFS Logical vs Allocated** meter, **Top Directories** bars, **Scan History Trend** graph, and an interactive 3-chapter **Storage Storyline** with automatic user profile detection and Play/Pause tour. |
| **Smart Scan** | 15 strictly validated declarative JSON rules (`resources/rules/`) covering Chrome, Safari, Firefox, Edge, Teams, Zoom, Slack, Discord, Spotify, WhatsApp, Telegram, Adobe, Office, Homebrew, and user logs. Checks running apps and never uses shell commands. |
| **Storage Explorer** | Interactive directory breakdown showing **Logical (Apparent)** vs **On Disk (Real)** bytes, `Sparse / Clones` indicators, and full scan coverage/permission limitations. |
| **Large Files** | Configurable thresholds (`100 MB`, `500 MB`, `1 GB`, `5 GB`), search, sort, `Sparse` badges, Reveal in Finder, manual selection only. |
| **Duplicate Files** | 4-stage exact verification: size → partial hash → SHA-256 → byte-by-byte confirmation. Skips hard links & cloud placeholders and enforces retaining at least one copy per group. |
| **Applications** | Installed `.app` bundles with bundle ID, version, Mach-O architecture (`arm64` / `x86_64` / Universal), running status, and separate bundle vs cache vs support sizes. |
| **Downloads** | Categorizes DMG, PKG, ZIP, TAR, downloaded `.app` bundles, documents, and media with type, age, and search filters. |
| **Trash** | Read-only inspector for `~/.Trash` (never auto-empties Trash). |
| **Developer Tools** | Hidden by default unless detected or enabled in Settings. Covers Android SDK/NDK/AVDs, Flutter `flutter.ndkVersion` project dependency analysis, Xcode, Gradle, Maven, Go, npm, Yarn, pnpm, pip, Homebrew, Docker (volumes protected), Ollama, JetBrains, and VS Code. |
| **Cleanup History** | Local SQLite scan trend graph and cleanup audit logs with per-item outcomes (`succeeded`, `failed`, `skipped`, `dry_run_ok`). |
| **Settings** | Theme (`System` / `Light` / `Dark`), concurrency, thresholds, exclusions, retention, DB reset, and a **File Types & Categories** editor backed by backward-compatible `categories.json`. |

### 28 Audience-Friendly Storage Categories (Configurable)

Built-in defaults live in [default_categories.json](internal/categorizer/default_categories.json), covering **Photos & RAW**, **Videos & Cinema**, **Music & Sound Libraries**, **Design & Creative**, **3D & CAD Models**, **eBooks & Comics**, **Fonts**, **Games**, **Device & App Backups** (`MobileSync/Backup`), **AI & ML Models** (Ollama/HuggingFace/GGUF), **Datasets & Databases**, **Mail & Messages**, **Developer Tools**, **Virtual Machines** (Docker/UTM/Parallels/VMware), and more.

Users can add custom categories or remap extensions via **Settings → File Types & Categories**. Overrides are stored separately in `~/Library/Application Support/MacSpace/categories.json` and preserved across updates.

---

## Install (macOS 13+, Apple Silicon & Intel)

1. Download the latest `MacSpace-<version>-universal.dmg` and `SHA256SUMS.txt` from [GitHub Releases](https://github.com/vishalHasGithub/MacSpace/releases).
2. *(Optional)* Verify integrity:
   ```bash
   shasum -a 256 -c SHA256SUMS.txt
   ```
3. Open the `.dmg` and drag **MacSpace.app** into **Applications**.
4. Because MacSpace is distributed free without a paid Apple Developer ID certificate, macOS Gatekeeper prompts on first launch. After trying to open it once, go to **System Settings → Privacy & Security** and click **Open Anyway** next to MacSpace.
   *(Do not disable Gatekeeper globally.)*

### Uninstall

1. Quit **MacSpace**.
2. Drag `/Applications/MacSpace.app` to Trash.
3. *(Optional)* Delete local settings, custom categories, and SQLite history:
   `~/Library/Application Support/MacSpace`

---

## Build From Source (No Node.js Required)

Requires only **Go 1.26+** and **Xcode Command Line Tools** on macOS.

```bash
git clone https://github.com/vishalHasGithub/MacSpace.git
cd MacSpace

# Verify formatting, static analysis, and race-detected tests
go vet ./...
go test -race ./...

# Optional: regenerate bundled Wails v3 JS bindings (zero npm/Node needed)
# wails3 generate bindings -b -d frontend/bindings .

# Build local MacSpace.app, DMG installer, and SHA256SUMS.txt
sh build/package_macos.sh
```

---

## Security & Safety Architecture

- **No generic shell exec or raw-path deletion API** exposed to the frontend.
- **Immutable cleanup plans:** Cleanup executes strictly against server-issued candidate IDs inside a sealed plan after explicit confirmation.
- **Protected locations denylist:** `/System`, `/usr`, `/bin`, `/sbin`, `/private`, `/Library`, `~/.ssh`, `~/.gnupg`, Keychains, Mail, Messages, Photos Libraries, iCloud Drive, browser passwords/bookmarks/cookies/history, entire `Application Support`, and Docker volumes.
- **TOCTOU & symlink protection:** Revalidates `(Dev, Ino, Mode, Size, ModTime)`, mount boundaries, and symlink-free canonical paths immediately before execution.
- **Strict XSS-safe frontend:** Content Security Policy (`default-src 'self'`), zero external origins, and safe DOM/SVG builders (`textContent` / `createElementNS`).

See [SECURITY_POLICY.md](docs/SECURITY_POLICY.md) and [THREAT_MODEL.md](docs/THREAT_MODEL.md) for details.

---

## Contributing & Community

Pull requests from the community are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for how to fork, test, sign commits, and open a PR.

Every public committer is recognized in [CONTRIBUTORS.md](CONTRIBUTORS.md).

## Automated Release Verification

Every commit/PR to `main` and every `v*` tag passes our multi-stage GitHub Actions pipeline ([release.yml](.github/workflows/release.yml)): `gofmt`, `go vet`, JSON validation, XSS/offline/shell hygiene checks, tag/version consistency check, `go test -race`, `govulncheck`, Universal (`arm64` + `amd64`) binary verification, read-only DMG mount test, code signature check, and SHA-256 verification before any release is published.

## Documentation

- [CONTRIBUTING.md](CONTRIBUTING.md) — Pull request & development guidelines
- [CONTRIBUTORS.md](CONTRIBUTORS.md) — Public contributors & committers roster
- [docs/RELEASING.md](docs/RELEASING.md) — Zero-cost release guide
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — System architecture
- [docs/SECURITY_POLICY.md](docs/SECURITY_POLICY.md) — Security controls & protected paths
- [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md) — Threat model & mitigations
- [docs/CLEANUP_RULES.md](docs/CLEANUP_RULES.md) — JSON cleanup rule specification
- [docs/TEST_PLAN.md](docs/TEST_PLAN.md) — Testing strategy
- [docs/PROGRESS.md](docs/PROGRESS.md) — Persistent project status

## License

Released under the [MIT License](LICENSE).
