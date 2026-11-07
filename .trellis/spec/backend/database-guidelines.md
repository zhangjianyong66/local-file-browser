# Database Guidelines

This service has no database, ORM, or database migrations. Directory shortcuts
are shared application metadata persisted as a versioned JSON file; the
configured file system remains the source of browsable files. Sessions are held
in-memory in `sessionStore` and disappear on process restart.

Do not add a database abstraction for listings, sessions, or uploads. If
persistence changes, document its technology and migration workflow here
before adding repository code.

Shortcut files contain schema version 1, a revision, and ordered path/name
entries. Their default location is the user configuration directory under
`local-file-browser/shortcuts/<SHA-256 of absolute physical root>.json`.
`shortcuts_file`, `FILE_BROWSER_SHORTCUTS_FILE`, and `-shortcuts-file` can
override it, following the normal configuration precedence. Keep this file
outside the browse root. A file is managed by one process only.

Serialize reads and mutations with a mutex and reject stale revisions. Write
a mode-0600 temporary file in the same mode-0700 directory, sync and close it,
then atomically rename it. Failed reads/writes must not replace saved data.
Missing files start empty; malformed files and unknown schema versions are
errors. No migration is currently needed; future versions require an explicit
migration and a backup rather than silently treating unknown data as empty.
To move storage, stop its owning process, copy the file with restricted
permissions, and update the configured path before restarting.

User-controlled paths are relative to the configured root and must be opened
through the persistent `os.Root` (`server.rootFS`). Never validate a path and
then reopen an unchecked string path. See `file-browser-contract.md` and the
symlink/root-replacement tests in `main_test.go`.
