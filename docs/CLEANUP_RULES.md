# MacSpace — Cleanup Rule Specification

## 1. Design Goals

- Declarative, structured JSON definitions under `resources/rules/`.
- Validated strictly against a Go schema validator on load; invalid or unsupported rules **fail closed** (skipped and logged, never partially applied).
- **Zero executable content:** JSON rules must never contain shell commands, scripts, regexes prone to catastrophic backtracking, or arbitrary binary paths.
- Every rule references a **trusted, predefined Go cleanup handler ID** registered in code.

## 2. Rule Schema (v1 Draft)

```json
{
  "schema_version": 1,
  "id": "com.google.chrome.cache",
  "version": "1.0.0",
  "display_name": "Google Chrome Cache",
  "description": "Cached web images, scripts, and temporary media files stored by Google Chrome.",
  "category": "application_caches",
  "application": {
    "name": "Google Chrome",
    "bundle_ids": ["com.google.Chrome"],
    "running_check": "warn_and_skip"
  },
  "supported_macos": {
    "min": "13.0",
    "max": ""
  },
  "allowed_roots": [
    "$HOME/Library/Caches/Google/Chrome"
  ],
  "excluded_paths": [
    "$HOME/Library/Application Support/Google/Chrome"
  ],
  "match": {
    "relative_globs": ["*/Cache/*", "*/Code Cache/*", "Default/Cache/*", "Default/Code Cache/*"],
    "min_age_hours": 0,
    "entry_types": ["file", "directory"],
    "exclude_symlinks": true,
    "exclude_cloud_placeholders": true
  },
  "risk": "LOW_RISK",
  "dependencies": {
    "check_id": "none"
  },
  "cleanup": {
    "handler_id": "trash_validated_path",
    "strategy": "move_to_trash",
    "reversible": true,
    "requires_confirmation": true,
    "auto_selectable": true
  },
  "regeneration": "Chrome automatically recreates cache files as you browse. Pages may load slightly slower on the first visit.",
  "user_explanation": "Removes temporary cached web assets only. Bookmarks, passwords, history, cookies, extensions, and logged-in sessions are not touched."
}
```

## 3. Required Fields & Validation Rules

| Field | Validation |
|---|---|
| `schema_version` | Must match supported integer schema version (`1`). |
| `id` | Unique lowercase identifier matching `^[a-z0-9._-]+$`. |
| `version` | Valid semver string. |
| `display_name`, `description`, `user_explanation`, `regeneration` | Non-empty plain text. |
| `category` | Must match an enum value in `internal/models`. |
| `supported_macos.min` | Valid version string (default `13.0`). Rules outside current OS range are disabled. |
| `allowed_roots` | Non-empty array of absolute paths or `$HOME/...` tokens. Must not include protected paths, `/`, `/Library`, or entire `~/Library/Application Support`. |
| `excluded_paths` | Optional explicit exclusions; always enforced in addition to the global protected-path denylist. |
| `match` | Bounded relative globs (no `..` traversal, no absolute globs); `exclude_symlinks` and `exclude_cloud_placeholders` cannot be set to `false` by JSON. |
| `risk` | Must be one of `LOW_RISK`, `REVIEW_REQUIRED`, `PROTECTED`, `UNKNOWN`. |
| `cleanup.handler_id` | Must exist in the Go trusted handler registry. Unknown handlers fail closed. |
| `cleanup.auto_selectable` | **Forbidden** (`false` enforced) when `risk` is `REVIEW_REQUIRED`, `PROTECTED`, or `UNKNOWN`. |
| `cleanup.requires_confirmation` | Must be `true` for all destructive/trash handlers. |
| Unknown JSON fields | Rejected (`DisallowUnknownFields`). |

## 4. Risk Classifications

- **`LOW_RISK`** — Recognized regenerable caches and temporary files, subject to running-app check, minimum age (if relevant), and full security path validation. May be pre-selected only after scan completes and clearly labeled.
- **`REVIEW_REQUIRED`** — Downloads, old installers, archives, duplicate files, unused SDKs, or potentially valuable items. **Never auto-selected.**
- **`PROTECTED`** — System files, credentials, personal docs, app databases, cloud-managed files, critical config. **Never eligible for cleanup execution.**
- **`UNKNOWN`** — Insufficient metadata/confidence to assess safety. **Never auto-selected or automatically deleted.**

## 5. Trusted Go Handler Registry (Planned for Phase 3/5/6)

- `read_only_estimate` (Phase 3): Reports candidate size and explanation only; performs no modification.
- `trash_validated_path` (Phase 5): Revalidates item via `security.Validator` and moves to macOS Trash via native API.
- `developer_sdk_command` (Phase 6): Strictly scoped Go wrapper around approved official CLI tools (e.g., Android `sdkmanager`) after project dependency verification.

No rule may invoke `sh`, `bash`, `zsh`, `osascript`, or `rm`.
