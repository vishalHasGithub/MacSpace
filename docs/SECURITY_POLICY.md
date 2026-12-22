# MacSpace — Security Policy

## 1. Security Posture

MacSpace handles operations on personal user filesystems. Its security design assumes that **a bug, stale scan result, maliciously crafted file tree, symlink race, or compromised frontend input could attempt to delete unintended data**. Every safety mechanism therefore **fails closed**.

## 2. Core Principles

1. **Least privilege:** Run strictly as the normal logged-in user. Never request `sudo`, root, or privilege escalation.
2. **Centralized validation gate:** All cleanup, Trash, and Reveal-in-Finder operations must pass through `internal/security.Validator`. No subsystem may call `os.Remove`, `os.RemoveAll`, or Trash APIs directly outside the validated executor.
3. **Immutable cleanup plans:** Cleanup executes only items contained in a sealed, server-side `CleanupPlan` generated after explicit user selection and confirmation. The frontend cannot pass arbitrary file paths directly to a delete method.
4. **No arbitrary execution:**
   - Never expose a generic shell/command execution function to the frontend.
   - Never allow JSON rules to contain shell commands, scripts, or executable strings.
   - Official developer CLI commands (Phase 6, e.g., `sdkmanager`) must use fixed binary allowlists, validated literal arguments, and `exec.Command` (never `sh -c`).
5. **Trash first:** Default cleanup moves approved items to macOS Trash via native APIs (`NSFileManager`). Permanent deletion is disabled by default and requires a separate, explicit user confirmation.
6. **Fail closed:** If path canonicalization, mount verification, symlink checks, or file identity revalidation fail or return unexpected errors, skip the item and log the failure.

## 3. Protected Paths (Hard Denylist)

Generic and automated cleanup **must always reject**:

### OS & System Paths
- `/System`
- `/usr`
- `/bin`
- `/sbin`
- `/private` (including `/private/etc`, `/private/var/db`, etc.; narrowly scoped temp handling only via explicit trusted handlers where safe)
- `/Library` (from generic cleanup)
- `/cores`, `/dev`, `/net`, `/home` (automounter)
- Boot, recovery, EFI, and firmware directories (`/System/Volumes/Preboot`, `/System/Volumes/Recovery`, `/System/Volumes/Update`, `/System/Volumes/VM`, `/System/Volumes/iSCPreboot`, etc.)
- Any volume root (`/`, `/System/Volumes/Data`, `/Volumes/*` roots)

### Credentials, Keys & Security Stores
- `~/.ssh` (SSH keys and config)
- `~/Library/Keychains` and `/Library/Keychains`
- `~/.gnupg` (GPG keys)
- `~/.aws`, `~/.kube`, `~/.docker/config.json`, `~/.netrc`, `~/.git-credentials`, `~/.config/gh`
- Password manager databases (1Password, Bitwarden, KeePass, etc.)
- Browser credentials, passwords, cookies, bookmarks, profiles, history, sessions, and extensions

### Personal & Managed Application Data
- `~/Documents`, `~/Desktop`, `~/Pictures`, `~/Movies`, `~/Music` (protected from automated/rule cleanup; individual user-selected review allowed only in dedicated manual tools like Large Files / Duplicates with explicit selection)
- `~/Pictures/Photos Library.photoslibrary` and other `*.photoslibrary` bundles
- `~/Library/Mail`
- `~/Library/Messages`
- `~/Library/Contacts`, `~/Library/Calendars`, `~/Library/Safari` (except narrowly verified cache subpaths if safe)
- `~/Library/Application Support` as a whole (never treat as a cache; only specific verified cache subpaths allowed)
- Application databases (SQLite/CoreData/Realm stores inside app support/containers)
- Docker persistent volumes
- Git repositories and uncommitted working trees

### Cloud-Managed & Synced Data
- `~/Library/Mobile Documents` (iCloud Drive)
- `~/Library/CloudStorage` (Dropbox, Google Drive, OneDrive, Box, etc.)
- Files marked `SF_DATALESS` (evicted cloud placeholders)

## 4. Validation Checklist (Every Operation)

Before executing any cleanup item, `internal/security.Validator` verifies:

1. **Plan membership:** Item ID exists in the active immutable `CleanupPlan`, is approved, and has not already been executed.
2. **Non-empty, normalized path:** Reject empty paths, NUL bytes, control chars, relative paths, and `..` traversal components.
3. **Allowed root check:** Path must reside strictly inside an approved root for the originating rule or feature (e.g., `~/Library/Caches/<specific-app>`).
4. **No symlink escape:** Walk parent components from root using `lstat` (and `openat`/`O_NOFOLLOW` where opening/inspecting); reject if any parent component is a symlink pointing outside allowed roots or if target itself is unexpectedly a symlink.
5. **Canonical path verification:** Confirm `filepath.EvalSymlinks` resolves to the exact expected path inside the allowed root and outside every protected path.
6. **Mount point boundary:** Verify `st_dev` matches the expected volume recorded during scanning. Reject unexpected mount points or volume changes.
7. **Protected path check:** Confirm canonical path does not equal, sit above (parent of), or sit beneath any protected location.
8. **File identity revalidation (TOCTOU mitigation):** Compare current `(Dev, Ino, Mode, Size, ModTime)` against the scan snapshot. Reject if modified, replaced, or changed type (file ↔ dir ↔ symlink).
9. **Running application check:** If the rule requires the target app to be closed, re-check running state immediately prior to execution.
10. **Dependency check (Developer Tools):** Never remove SDK/NDK components confirmed as required by detected projects.

## 5. Privacy & Data Handling

- Zero network calls at runtime; verify no outbound sockets or analytics SDKs exist.
- Store only minimal metadata in local SQLite (aggregate category totals, timestamps, coverage notes, cleanup outcomes, user preferences).
- Do not store file contents.
- Avoid unnecessarily persisting sensitive user filenames.
- Provide clear UI actions to clear scan history, cleanup history, and reset the local database.

## 6. macOS Permissions (TCC)

- Operate cleanly without Full Disk Access (FDA).
- Report inaccessible directories clearly in scan coverage.
- Only offer concise instructions for enabling FDA if the user chooses to scan protected user locations (e.g., Mail/Messages/Trash visibility).
- Never bypass or manipulate TCC databases or entitlements.
- Do not repeatedly prompt for permissions.

## 7. Settings Guardrails

No user setting may disable:
- Protected path enforcement
- Symlink escape protection
- Mount-point boundary verification
- Canonical path validation
- File identity revalidation
- Immutable cleanup plan enforcement
- Prohibition on arbitrary shell execution
