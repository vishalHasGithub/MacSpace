# AGENTS.md — MacSpace Persistent AI Instructions

> Read this file and `docs/PROGRESS.md` before making any code, config, or architectural changes.

## Project Summary

**MacSpace** — *Understand. Review. Reclaim.*
A lightweight, offline, privacy-first macOS desktop application (Go + Wails + HTML5/CSS3/Vanilla JS + native macOS WebKit + SQLite) that helps ordinary Mac users understand storage consumption, identify unnecessary files, and safely recover disk space.

- **Target OS:** macOS 13+ (Apple Silicon `arm64` and Intel `amd64`)
- **Non-negotiables:** Completely offline at runtime, no auth/accounts, no cloud/APIs/telemetry/analytics/AI/CDNs, no admin/sudo privileges for normal operations, no Electron/React/Angular/Vue/Next.js, free & open-source dependencies only.
- **Safety priority order:** 1. Data safety → 2. Accuracy → 3. Transparency → 4. Privacy → 5. Performance → 6. UX → 7. Additional features.

## Critical Safety Rules

1. **Never perform destructive operations** on the developer's actual filesystem during development or automated testing. All tests must use isolated `t.TempDir()` fixtures.
2. **Never run unrestricted `rm -rf`**.
3. **Never expose** a generic shell execution function or unrestricted file deletion API to the frontend.
4. **Never allow JSON cleanup rules** to contain executable shell commands; rules map strictly to trusted, predefined Go handlers.
5. **Fail closed** whenever canonical path identity, mount boundary, or file state cannot be verified.
6. **Never traverse symlinks** by default, cross into external/network volumes unprompted, or open/download iCloud placeholder files.
7. **Never request sudo/admin privileges** for normal operations.
8. **Never delete** protected locations, credentials, browser profiles/bookmarks/passwords/cookies, Photos/Mail/Messages stores, or personal documents automatically.
9. **Trash first:** Cleanup (Phase 5+) moves approved items to macOS Trash via native APIs. Permanent deletion is off by default and requires separate explicit confirmation.
10. **Phase gate:** Do not enable any file deletion/cleanup execution before Phase 5 security and race-condition tests pass and the user explicitly approves it.

## Architecture & Conventions

- **Language & runtime:** Go (currently `go1.26.3 darwin/arm64` locally), Wails (v3 vs v2 decision tracked in `docs/ARCHITECTURE.md` and `docs/PROGRESS.md`).
- **Frontend:** Pure HTML5, CSS3, and Vanilla JavaScript served via `embed.FS` with locally bundled SVG icons (no emojis as primary UI icons, no external CDNs).
- **Persistence:** Local SQLite database with schema migrations; no file contents stored; minimal sensitive metadata retention.
- **Configuration & rules:** Structured JSON validated strictly against schemas.
- **Dependencies:** Prefer Go standard library. Check local availability before installing anything. Explain why every new dependency is needed and obtain approval before large installs.
- **Platform code:** Isolate macOS-specific APIs under `internal/platform/darwin/`.
- **Error handling:** Never silently ignore permission errors; record inaccessible directories and expose scan coverage limitations.
- **APFS awareness:** Distinguish logical file size from allocated disk space; do not double-count hard links; label reclaimable estimates clearly when exact APFS impact cannot be guaranteed.

## Repository Layout

See `docs/ARCHITECTURE.md` for the authoritative layout (adapts cleanly to the approved Wails version).

## Development & Verification Workflow

At the start of each phase:
1. Read `AGENTS.md`, `docs/PROGRESS.md`, and relevant docs under `docs/`.
2. Review current code and existing tests.
3. Propose a focused implementation plan, risks, and open decisions.
4. Get user approval for major architectural changes or new dependencies.

At the end of each phase:
1. Run `gofmt` check, `go vet ./...`, `go test -race ./...` (where supported), and build the app.
2. Run static/security checks (`govulncheck` / `golangci-lint` if installed and approved).
3. Report **actual** test and build outputs — never fabricate results, screenshots, or benchmarks.
4. List implemented features, modified files, known limitations, and unresolved security concerns.
5. Update `docs/PROGRESS.md`.
6. When committing, use signed commits (`git commit -S`) whenever a signing key is configured locally, and keep `CONTRIBUTORS.md` updated for any new public committers.
7. Stop and wait for user approval before starting the next phase.
