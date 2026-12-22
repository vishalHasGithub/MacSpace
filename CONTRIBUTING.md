# Contributing to MacSpace

Thank you for helping make **MacSpace** safer, faster, and more useful for every Mac user! Pull requests, bug reports, category definitions, and documentation improvements are warmly welcomed.

## Quick Start

1. **Fork** the repository on GitHub and clone your fork locally.
2. **Create a branch** from `main`:
   ```bash
   git checkout -b feat/my-improvement
   ```
3. **Prerequisites (free & local):** Go `1.26+` and Xcode Command Line Tools on macOS. No Node.js/npm or paid services required.
4. **Make focused changes** and add tests using isolated `t.TempDir()` fixtures (never touch real user directories in tests).
5. **Run all checks locally before opening a PR:**
   ```bash
   gofmt -w app.go main.go internal/ tests/
   go vet ./...
   go test -race -count=1 ./...
   ```
6. **Add yourself to [CONTRIBUTORS.md](CONTRIBUTORS.md)** in your PR so your contribution is listed publicly.
7. **Commit with a signed commit** if you have GPG or SSH signing configured:
   ```bash
   git commit -S -m "Add clear summary of change"
   ```
8. **Open a Pull Request** against `main`.

## Automated Checks (Every PR)

Every PR automatically runs the verification pipeline in [.github/workflows/release.yml](.github/workflows/release.yml):
- `gofmt` formatting check
- `go vet ./...`
- JSON schema sanity checks (`resources/rules/*.json` and `internal/categorizer/default_categories.json`)
- Security & offline hygiene checks (no dynamic `innerHTML`/`eval`, no external CDN URLs, no `rm -rf`/`sh -c` in production code)
- `go test -race -count=1 ./...`
- `govulncheck ./...`
- Universal (`arm64` + `amd64`) macOS build, signature check, and DMG mount verification

## Non-Negotiable Project Rules

Please ensure every contribution respects:

1. **100% offline & zero cost:** No cloud APIs, paid services, telemetry, analytics, accounts, or external CDNs.
2. **Data safety first:** Never weaken `internal/security/validator.go`, protected paths, symlink/mount checks, or TOCTOU identity revalidation.
3. **No arbitrary execution:** JSON cleanup rules must never contain shell commands; never expose generic shell execution or raw-path deletion APIs to the frontend.
4. **Trash first:** Cleanup operations must go through `CleanupPlan` and native macOS Trash by default.
5. **Safe frontend DOM:** Use `el()` / `textContent` / `createElementNS` — never pass untrusted filesystem strings to `innerHTML`.
6. **Backward compatibility:** Changes to `default_categories.json`, config JSON, or SQLite schemas must preserve existing user overrides and data.
7. **Safe testing:** All automated tests must run solely inside `t.TempDir()`.

## Updating Categories & Rules

- **New file extensions / categories:** Edit [internal/categorizer/default_categories.json](internal/categorizer/default_categories.json) and add test cases to [internal/categorizer/categorizer_test.go](internal/categorizer/categorizer_test.go).
- **New cleanup rules:** Follow [docs/CLEANUP_RULES.md](docs/CLEANUP_RULES.md), add a JSON file under `resources/rules/`, and verify `internal/rules` tests pass.

## Reporting Security Issues

Please avoid posting sensitive exploit details in public issues if they could put users at risk. Open a minimal issue asking for a private contact path or submit a draft GitHub Security Advisory on the repository.
