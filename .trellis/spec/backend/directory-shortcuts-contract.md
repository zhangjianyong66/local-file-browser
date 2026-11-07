# Directory Shortcuts Contract

## 1. Scope / Trigger

Apply when changing shared directory favorites, persistence, configuration or
the shortcut UI. There is one list per service browse root, shared by every
authenticated device; there are no per-user accounts. See database-guidelines.md
for storage technology and migration rules.

## 2. Signatures

- GET /api/shortcuts returns `{revision, entries: [{path, name}]}`.
- POST /api/shortcuts accepts `{revision, action, path, name?, direction?}`.
- Actions: `add`, `rename`, `remove`, `move`; directions: `up`, `down`.
- Optional storage override: JSON `shortcuts_file`, environment
  `FILE_BROWSER_SHORTCUTS_FILE`, flag `-shortcuts-file`, in normal config priority.

## 3. Contracts

- The API requires a login session and retains management API origin checks;
  HTML preview tokens never grant access. Responses are not cached.
- The JSON file is `{version: 1, revision, entries}`. Missing files represent
  revision 0 and an empty array. Unsupported versions or corrupt data are errors,
  not empty lists. Revisions are nonnegative JavaScript-safe integers.
- Serialize reads and mutations, compare revisions before modifying, and return
  the authoritative complete snapshot after success. Stale requests cannot
  overwrite newer changes. Duplicate add and boundary move are no-ops and do
  not increase the revision.
- Paths are canonical UTF-8 root-relative paths (empty for root), at most 4096
  bytes, without control characters. Add opens the target with server.rootFS
  and verifies that it is a directory. Existing favorites can be renamed,
  removed or reordered even if their target no longer exists.
- At most 200 entries. Names are trimmed, contain 1–200 Unicode characters,
  and reject control characters. Requests are limited to 32 KiB; stored JSON
  to 2 MiB. New entries append; identical paths cannot appear twice.
- Default storage uses os.UserConfigDir(), local-file-browser/shortcuts, and
  a SHA-256 filename derived from the absolute physical browse root. Keep it
  outside the browsable root. Explicit overrides are administrator settings.
- Persist with a restricted temporary file in the destination directory,
  sync, close and atomic rename. Failed persistence cannot report success or
  replace existing data. One process owns a storage file.
- Unavailable storage must not prevent the ordinary file browser from starting.
  Errors must not expose physical storage paths or secrets.

## 4. Validation & Error Matrix

| Condition | Response |
| --- | --- |
| Missing session / preview token used as session | 401 |
| Opaque origin or cross-site management request | 403 |
| Unsafe or outside-root path | 403 |
| Invalid payload, action, direction, name, file target, or entry limit | 400 |
| Missing directory on add or missing saved entry on mutation | 404 |
| Revision mismatch | 409; refresh snapshot and ask user to retry |
| Request above limit | 413 |
| Unsupported HTTP method | 405 |
| Corrupt/unreadable storage or failed write | 500; preserve original data |

## 5. Good / Base / Bad Cases

- Good: two devices submit revision 3; one succeeds, the other receives 409.
- Base: repeat add preserves the original custom name and order.
- Bad: accept an entire stale client list and silently replace newer data.
- Bad: check whether a stale target exists before allowing removal.

## 6. Tests Required

Run go test -race ./..., go vet ./..., go build ./..., and
node --test scripts/*.test.cjs. Assert authentication and root boundaries,
duplicate and invalid entries, canonical/special paths, rename/remove/move of
missing targets, revision conflicts, permissions, restart persistence, corrupt
data preservation, write-failure recovery, configuration priority and limits.
Browser checks cover desktop/mobile navigation, manager actions, long names,
focus, failed targets, shared devices and existing routing/search/preview.

## 7. Wrong vs Correct

Wrong: catch a storage decode error, return an empty array, then write it back.

Correct: return a retryable storage error, retain the file unchanged, and only
publish a new snapshot after a validated, revision-checked atomic write succeeds.
