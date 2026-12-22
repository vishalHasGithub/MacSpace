# MacSpace — Threat Model

## 1. Scope & Assets

**Assets to protect:**
1. User personal files, photos, messages, mail, and documents.
2. User credentials, SSH/GPG keys, keychains, browser profiles, and app databases.
3. macOS system integrity and application stability.
4. User privacy (filenames, usage patterns, directory structure).
5. Accuracy of storage reporting and user trust.

**Trust Boundaries:**
- **TB1:** Frontend (`WKWebView` JS) ↔ Go backend (Wails IPC).
- **TB2:** JSON rule definitions (`resources/rules/*.json`) ↔ Go Rule Engine.
- **TB3:** Go backend ↔ macOS filesystem (untrusted/mutable/concurrent state).
- **TB4:** Go backend ↔ external CLI tools (only approved fixed invocations in Phase 6+).
- **TB5:** Local SQLite DB & JSON config on disk.

## 2. STRIDE Analysis & Mitigations

| ID | Threat | Category | Impact | Mitigation |
|---|---|---|---|---|
| T1 | **Symlink escape attack** — symlink inside a cache/downloads dir points to `~/.ssh` or `/System`. | Elevation / Tampering | Critical | Never follow symlinks during scanning; walk components with `lstat`/`O_NOFOLLOW`; reject any canonical path outside allowed root or inside protected paths. |
| T2 | **TOCTOU race condition** — file scanned as safe cache is replaced by symlink or user doc before cleanup executes. | Tampering | Critical | Capture `(Dev, Ino, Mode, Size, ModTime)` at scan time; revalidate immediately before cleanup; fail closed on any mismatch; operate on file descriptors/validated parents where supported. |
| T3 | **Path traversal / malformed paths** — `../`, NUL bytes, Unicode normalization tricks, or empty paths reach cleanup or Finder API. | Tampering | Critical | Clean and reject relative/traversal/control-byte paths; compare canonical `EvalSymlinks` results against strict root prefixes with path separator boundaries (prevent `/foo/bar2` matching `/foo/bar`). |
| T4 | **Cross-mount traversal** — scan or cleanup crosses into external drives, network shares (SMB/NFS), or virtual mounts. | Tampering / DoS | High | Record root `st_dev` at scan start; never cross where `entry.Dev != root.Dev` unless user explicitly selects that volume. |
| T5 | **Arbitrary command injection via JSON rules** — malicious or corrupted rule injects shell commands. | Elevation | Critical | Strict JSON schema with no shell/command fields; rules reference only trusted predefined Go handler IDs; validate rules on load and reject invalid ones. |
| T6 | **Compromised / buggy frontend IPC** — frontend sends arbitrary file paths or commands to backend. | Elevation / Tampering | Critical | Backend exposes only typed domain methods; no generic `exec()` or `deletePath()`. Deletion executes strictly via server-side immutable `CleanupPlan` IDs created from scan candidates. |
| T7 | **Hard-link double counting & data loss** — hard-linked files reported as duplicates or independent reclaimable space. | Information Integrity / Repudiation | High | Track `(st_dev, st_ino)` for `st_nlink > 1`; count allocated size once; never group hard links sharing an inode as duplicates. |
| T8 | **Cloud placeholder hydration** — reading/hashing iCloud or OneDrive dataless files triggers massive downloads or stalls. | DoS / Privacy / Cost | High | Check Darwin `SF_DATALESS` flag and cloud paths (`~/Library/Mobile Documents`, `~/Library/CloudStorage`) before opening; skip content hashing and flag as cloud-managed. |
| T9 | **Accidental deletion of active/valuable data** — removing browser profiles, app DBs, running app caches, Docker volumes, or active Android NDKs. | Tampering | Critical | Strict risk classifications; never auto-select `REVIEW_REQUIRED`/`UNKNOWN`; running-app checks; project dependency checks (Flutter/Gradle); Trash-first execution; never auto-remove Docker volumes or entire Application Support. |
| T10 | **False cleanup success reporting** — UI claims space freed when Trash move failed or file is still in Trash. | Repudiation / Integrity | Medium | Report per-item status (`succeeded`, `failed`, `skipped`); explicitly explain moving to Trash does not free disk space until emptied; re-measure volume after cleanup. |
| T11 | **External CLI argument injection (Phase 6)** — malicious path or project config injects flags into `open -R` or `sdkmanager`. | Elevation | High | Use `exec.Command` with separate argument slice (never shell); prefix/validate arguments against strict allowlists; pass `--` where supported; validate paths through `security.Validator`. |
| T12 | **XSS / UI injection from malicious filenames** — filename containing `<script>` or HTML renders in WebKit UI. | Tampering / Info Disclosure | High | Escape all untrusted filesystem strings; prefer `textContent` and safe DOM construction over `innerHTML`; apply strict Content Security Policy (CSP) disallowing external origins and inline eval. |
| T13 | **Local SQLite / config tampering** — user or process modifies config to disable safety checks or inject DB entries. | Tampering | Medium | Parameterized SQL queries only; hard-coded security guardrails not overridable via config JSON; graceful handling of corrupt config/DB. |
| T14 | **Privacy leakage / telemetry drift** — future dependency phones home or persists sensitive filenames. | Info Disclosure | High | Offline-only policy; audit Go dependencies on every addition; no external CDNs/fonts; minimal DB persistence with clear/reset options. |
| T15 | **Unbounded resource exhaustion (DoS)** — deep nested directories, millions of files, or huge sparse files exhaust RAM/CPU. | DoS | Medium | Bounded worker pool, top-N structures, streaming hashing, symlink loop immunity, cancellation via `context.Context`. |

## 3. Residual Risks & Limitations

- **APFS CoW clones & local snapshots:** Exact physical bytes freed on deletion cannot be predicted deterministically without invasive privileged calls. Mitigation: always display reclaimable numbers as estimates and recalculate free space afterward.
- **Race window between check and `NSFileManager trashItemAtURL`:** Standard Cocoa Trash APIs take URLs rather than open directory file descriptors. Mitigation: narrow window via immediate pre-call identity/symlink checks, strict allowed-root validation, and keeping users informed on skipped/failed items.
- **Unsigned/unnotarized local builds (pre-Phase 8):** Gatekeeper warnings apply when distributing without an Apple Developer ID. Mitigation: never attempt to bypass Gatekeeper; document local build & optional signing/notarization steps.

## 4. Verification Requirements

Every critical threat (T1–T9, T12) must have dedicated automated tests in `tests/security/` and pass with `go test -race ./...` before Phase 5 cleanup execution is enabled.
