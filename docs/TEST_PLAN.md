# MacSpace — Test Plan

## 1. Safety Rules for Testing

- **Never run destructive tests against real user directories** (`~`, `/Applications`, `/Users`, etc.).
- Every filesystem, scanner, duplicate, and cleanup test must create isolated synthetic trees under `t.TempDir()`.
- All Go tests must pass with race detection enabled (`go test -race ./...`) where supported.
- Never fabricate test results, build outputs, or benchmark numbers.

## 2. Test Layers

### 2.1 Unit Tests (Co-located `*_test.go`)
- **Size & metadata calculation:** regular files, empty files, nested dirs, logical (`st_size`) vs allocated (`st_blocks * 512`) sizes, sparse files.
- **Hard links:** verify shared `(st_dev, st_ino)` files are counted once and never classified as reclaimable duplicates.
- **Symbolic links:** verify symlinks are not followed by default and symlink loops terminate cleanly.
- **Permission failures:** simulate unreadable (`0000`) dirs (skipping cleanly when running unprivileged) and verify coverage errors are recorded, not swallowed.
- **Categorization:** verify location + metadata + extension + app rules classify accurately and never mark files safe solely by extension/age/size.
- **Rule validation:** valid rule passes; unknown fields, traversal globs, protected `allowed_roots`, unknown `handler_id`, `auto_selectable: true` on non-`LOW_RISK`, invalid semver, and `exclude_symlinks: false` all fail closed.
- **Duplicate detection:** exact duplicates across nested dirs, same-size non-duplicates (partial hash mismatch and full SHA-256 mismatch), hard-link exclusion, minimum size filtering, retaining at least one copy invariant.
- **Application detection:** synthetic `.app` bundle with valid/corrupt `Info.plist`, bundle ID, version, arch, cache vs support mapping.
- **Android/Flutter analysis (Phase 6):** fixture Gradle files and mock Flutter SDK version references distinguishing confirmed vs unresolved NDK dependencies.
- **Database migrations (Phase 7):** clean schema init, upgrade from v1→vN, corrupt DB handling, history clear and full reset.

### 2.2 Integration Tests (`tests/integration/`)
- End-to-end Quick Scan / Deep Scan / Custom Directory scan over synthetic fixtures with progress event checks and cancellation mid-scan.
- Dry-run cleanup workflow: scan → candidate selection → immutable `CleanupPlan` → dry-run report → zero filesystem mutation.
- Cleanup cancellation between items and per-item outcome reporting (`succeeded`, `failed`, `skipped`).
- Simulated failed cleanup operation verifying accurate error reporting.

### 2.3 Security Tests (`tests/security/`) — Required Gate Before Phase 5 Cleanup
- **Path traversal:** `..`, encoded/mixed separators, NUL bytes, empty paths, relative paths, prefix confusion (`/tmp/allowed2` vs `/tmp/allowed`).
- **Protected paths:** attempts targeting `/System`, `/usr`, `/bin`, `/sbin`, `/private`, `/Library`, `~/.ssh`, Keychains, browser credentials, Mail/Messages/Photos, iCloud Drive, entire `~/Library/Application Support`.
- **Symlink escape:** symlink inside allowed cache root pointing to a temp "secret" outside allowed root (both leaf symlink and parent directory symlink).
- **TOCTOU / replaced file:** file scanned as regular cache file is replaced by another file, different inode, or symlink before cleanup executes — validator must reject.
- **Concurrent filesystem changes:** goroutine modifying/renaming/removing files while scanner and validator run under `-race`.
- **Plan enforcement:** attempting to execute an unapproved item, re-executing an already completed item, or passing a path not in the immutable `CleanupPlan`.
- **Cloud placeholder handling:** mock/flag handling ensuring dataless files are never opened for hashing.
- **Frontend safety:** verify strict CSP header/meta and XSS escaping on malicious filenames like `<img src=x onerror=alert(1)>`.

### 2.4 Performance Benchmarks (Phase 7)
- Synthetic deep tree benchmark (e.g., 50k–100k small files): measure scan duration, peak heap allocation (`go test -bench -benchmem`), and goroutine count.
- Duplicate hashing benchmark: verify bounded RAM usage on large synthetic files.

## 3. Quality Gates Per Phase

```bash
test -z "$(gofmt -l .)"
go vet ./...
go test -race ./...
# When installed & approved:
# govulncheck ./...
# golangci-lint run
```
Plus building the native macOS `.app` bundle and reporting exact output.
