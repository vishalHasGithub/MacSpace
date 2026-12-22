# MacSpace — Product Requirements Document

**Tagline:** Understand. Review. Reclaim.

## 1. Purpose & Audience

MacSpace is a standalone, offline, privacy-first macOS desktop application that helps ordinary Mac users answer three core questions:

1. **What is consuming my Mac storage?**
2. **What can I safely remove?**
3. **What should I never delete?**

Target users include students, professionals, home users, photographers, content creators, and software developers. Developer-specific tools remain hidden by default unless detected or explicitly enabled.

## 2. Priority Order

1. Data safety
2. Accuracy
3. Transparency
4. Privacy
5. Performance
6. User experience
7. Additional features

MacSpace must never sacrifice safety for extra reclaimable space and must not make unsupported claims about system performance improvements.

## 3. Non-Negotiable Constraints

- 100% offline at runtime; zero cloud services, paid APIs, telemetry, analytics, external AI, or external CDNs.
- No account, registration, or subscription required for core features.
- No administrator/sudo privileges required for normal operations.
- Support Apple Silicon (`arm64`) and Intel (`amd64`) Macs targeting macOS 13+.
- Distribute as a standalone `.app` bundle (and later `.dmg`) with zero runtime requirement for Go, Node.js, or Terminal.
- Free and open-source development dependencies only wherever possible.
- Lightweight, responsive, bounded-memory design.

## 4. User Interface & Navigation

Native macOS-inspired design: clean typography, rounded corners, subtle borders, consistent spacing, restrained animations, Light/Dark/System theme detection, resizable window, responsive layouts, keyboard navigation, accessible contrast, loading/empty/error states, tooltips, confirmation dialogs, and locally bundled SVG icons (no emojis as primary icons).

### Sidebar Sections

1. **Overview** — Disk capacity/used/available/estimated reclaimable, last scan date, scan completeness, usage chart, category breakdown, top apps & directories, recommended opportunities, Quick Scan & Deep Scan triggers.
2. **Smart Scan** — Live progress, current activity, file/dir counts, estimated reclaimable total, cancel, categorized recommendations with risk levels, manual selection, review dialog before cleanup. Never auto-select `REVIEW_REQUIRED` or `UNKNOWN` items.
3. **Storage Explorer** — Interactive directory breakdown and navigation with logical vs allocated sizes and permission coverage indicators.
4. **Large Files** — Thresholds (100 MB, 500 MB, 1 GB, 5 GB, custom), sort by size/date, filter by type/dir, search by name, reveal in Finder, open parent dir, metadata view, manual selection to Trash. Never auto-select.
5. **Duplicate Files** — Exact content duplicate detection (size → partial hash → SHA-256 → verification), side-by-side location/date comparison, retain at least one copy per group, skip hard links and cloud placeholders, manual selection only.
6. **Applications** — Installed apps with name, bundle ID, version, bundle size, path, recognized cache/support size, last modified, running status, arch, Reveal in Finder. Uninstall deferred to a later phase.
7. **Downloads** — DMG, PKG, ZIP, TAR, downloaded `.app` bundles, large/old downloads, duplicate installers with age/type/size filters. Explicit manual selection only.
8. **Trash** — Inspect user Trash safely; never auto-empty the entire Trash.
9. **Developer Tools** — Hidden by default unless tools are detected or user enables it. Covers Android SDK/NDK/emulators, Flutter (`flutter.ndkVersion` resolution), Xcode (DerivedData, archives, simulators, device support), Gradle, Maven, Go, Node/npm/Yarn/pnpm, Python/pip, Homebrew, Docker (never auto-remove volumes), Ollama models, JetBrains IDEs, VS Code.
10. **Cleanup History** — Local record of cleanup plans, timestamps, outcomes (succeeded/failed/skipped), and clear-history controls.
11. **Settings** — Theme, scan depth, scan concurrency, large file threshold, duplicate threshold, excluded directories, enabled modules, Developer Tools visibility, history retention, confirmation preferences, local DB reset, privacy info, version. Cannot disable fundamental security controls.

## 5. Functional Capabilities

### 5.1 Read-Only Storage Scanner
- Quick Scan (known locations), Deep Scan (accessible user dirs), and user-selected directory scans.
- Volume/disk metrics, directory and file sizes (logical vs allocated), extension, mtime, category, hidden flag.
- Permission error tracking with explicit coverage limitations (never silently ignored).
- Context-based cancellation, configurable concurrency, exclusion lists, bounded memory streaming/batching, and result caching.
- APFS awareness: sparse files, cloned files, hard-link deduplication, snapshots, shared container capacity, purgeable storage (where reliable), and clearly labeled estimates.
- Safe defaults: do not traverse symlinks, do not cross into external/network volumes unless explicitly selected, do not open/download iCloud placeholders.

### 5.2 Storage Categorization
Categories: Applications, Documents, Images, Videos, Music & Audio, Downloads, Archives, Installers, Application Caches, Application Support Data, Developer Tools, Virtual Machines, Containers, Logs, Temporary Files, Trash, iCloud & Cloud-Managed Files, System Files, Unknown/Uncategorized.
Classification uses location, metadata, extension, and app-specific rules — never extension, size, or age alone.

### 5.3 Application-Aware Cleanup (Progressive)
Initial/progressive coverage: Google Chrome, Safari, Mozilla Firefox, Microsoft Edge, Microsoft Teams, Zoom, Slack, Discord, Spotify, WhatsApp, Telegram, Adobe apps, Microsoft Office, and other common macOS apps.
Must distinguish caches from databases/user content, detect running state, explain what is removed, regeneration behavior, and consequences. Never delete browser credentials/bookmarks/profiles/history/cookies/sessions/extensions or messaging databases/media as generic cache cleanup.

### 5.4 Safe Cleanup Workflow (Phase 5+)
1. Scan → 2. Identify candidates → 3. Explain → 4. User selection → 5. Immutable cleanup plan → 6. Estimated recovery → 7. Explicit confirmation → 8. Revalidate all items → 9. Execute approved operations (Trash first) → 10. Record per-item results → 11. Recalculate available storage.
Permanent deletion is disabled by default and requires separate explicit confirmation. Cancellation supported between operations.

### 5.5 Permissions
Operate with standard user privileges. Detect macOS privacy restrictions (TCC) and explain optional Full Disk Access only when needed. Remain functional with limited permissions; never bypass macOS privacy controls or nag repeatedly.

### 5.6 Local Persistence
SQLite stores only necessary data: scan timestamps, category totals, scan coverage, recommendations, cleanup history/outcomes, preferences, and excluded paths. Never store file contents; avoid persisting unnecessary sensitive file names; support clearing history and resetting the DB.

## 6. Performance Targets (To Be Verified by Benchmark)

- Fast startup, low idle CPU and memory.
- Responsive UI during scans with incremental progress events.
- Bounded memory during deep scans (no unbounded in-memory file lists).
- No background daemons or continuous disk scanning.
- Do not claim targets are met until measured via benchmarks in Phase 7.
