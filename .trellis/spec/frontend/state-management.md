# Frontend State Management

There is no global state library or client-side server cache. Small page state
lives in `web/app.js`: current directory, selected file, selected name, and the
upload flag.

Server state is fetched on demand with `api`. `load` refreshes a directory and
clears selection; `show` fetches metadata and preview; successful uploads call
`load(current)`. The URL is used for directory navigation, markdown previews, and download/media
endpoints. Do not duplicate API data or retain stale entries after mutations.

## Listing Sort State

`currentEntries` holds only the current successful directory response; clear it
when a load starts and replace it after the latest response succeeds. Disable
`#sort-order` during loading and after failure so sorting cannot resurrect a
previous directory or replace an error state.

`sortMode` defaults to `modified-desc` on page load and survives directory
navigation and upload refresh within the page. The six modes combine `name`,
`size`, or `modified` with `asc` or `desc`. Sort a copy of entries for rendering,
keeping directories first in both directions. In size mode, directories use
name ascending; equal field values also use name ascending. Client-side name
comparison uses the Chinese locale with a deterministic string fallback.

Sorting rerenders the list without clearing selection, changing the preview,
or fetching the directory again. The API retains its directories-first,
name-ascending order; the browser applies the selected display order.

## Directory Routing Contract

### 1. Scope / Trigger

Apply this contract when changing directory navigation, asynchronous loading,
uploads that refresh listings, or authentication redirects.

### 2. Signatures

- `/` opens the root directory; `/?path=<relative-directory>` opens a directory.
- `/login.html?return=<encoded-directory-URL>` carries the login destination.
- `GET /api/list?path=<relative-directory>` returns the canonical directory path.
- `load(path, navigation)` uses `push` for user navigation and `replace` for
  initialization, history traversal, retry, and upload refresh.

### 3. Contracts

- Read `path` with URLSearchParams on startup and popstate; generate URLs with
  the same API so Chinese characters, spaces, `#`, and `%` round-trip correctly.
- A successful move to a different directory pushes history. Same-directory
  refresh and popstate replace the current entry without adding history.
- Track the requested target separately from the last successfully loaded
  directory. Retry and login return use the target.
- Directory changes clear file selection and preview; refreshing does not
  restore selected files or scroll position.
- Only the latest directory or preview request may update UI state or trigger
  a 401 redirect. Uploads stay bound to the directory where they started;
  completing an upload cannot navigate away from a newer directory.

### 4. Validation / Error Matrix

| Event | Required behavior |
| --- | --- |
| Directory fetch fails | Retain target URL; show retry and return-to-root actions; disable upload |
| Current API request returns 401 | Login with the target directory as return destination |
| Superseded request completes | Do not update state, messages, history, or login navigation |
| Login succeeds | Accept only same-origin `/` or `/index.html`; rebuild a `/` URL containing only path |
| Invalid login return address | Fall back to `/` |

### 5. Good / Base / Bad Cases

- Good: back/forward changes address, breadcrumbs, and listing together.
- Base: a root URL has no path query parameter.
- Bad: retry uses the previous successful directory after a target failed.

### 6. Tests Required

Run `node --test scripts/routing.test.cjs` for URL round-tripping, history,
failure actions, request ordering, upload navigation, 401 return, and unsafe
login destinations. Verify reload, back/forward, special directory names,
and re-login in a browser against a freshly built Go binary.

### 7. Wrong vs Correct

Wrong: initialize with `load()` regardless of URL or accept arbitrary login
return strings as redirect destinations.

Correct: initialize from URLSearchParams, use the target directory for retry,
and rebuild a validated same-origin directory URL before redirecting.

## Search State Contract

### 1. Scope / Trigger

Apply when changing search forms, results, preview or directory/upload interactions.

### 2. Signatures

searchFiles(query) calls /api/search with URLSearchParams. clearSearch(restore) invalidates search and optionally restores the directory. openFile(path, name) owns shared preview routing.

### 3. Contracts

- Default scope is the entire library; current scope uses the successfully loaded directory. Disable search during pending/failed directory loads.
- Submit with Enter/button; scope changes rerun the submitted query. Clear restores entries and sort mode. Active search disables directory sorting.
- Use AbortController plus request versions. Only current responses can render or redirect to login. Navigation, history, clear, new searches and upload refresh invalidate old searches and relevant previews.
- Escape full relative paths and metadata. File click reuses existing previews; a separate sibling button opens its parent directory and exits search.
- Search is not stored in the URL; refresh and login return preserve only the directory. Uploads remain bound to their original directory and successful refresh exits search.
- Distinguish loading, retryable failures, complete empty results and partial results. Never claim complete absence when truncated or skipped is nonzero. Wrap long paths and retain keyboard access on mobile.

### 4. Validation / Error Matrix

| Event | Behavior |
| --- | --- |
| Superseded response / 401 | Ignore rendering and redirect |
| Clear/navigation | Invalidate pending search and preview |
| Partial response | Visible warning even with zero matches |
| API failure | Escaped error and retry submitted query |
| Directory failure | Search and upload disabled |

### 5. Good / Base / Bad Cases

Good: clear restores the directory even after a late response. Base: search does not push history. Bad: sorting replaces active search results or errors.

### 6. Tests Required

Run node --test scripts/routing.test.cjs. Cover scope switching, late responses/401, clear, navigation, preview invalidation, upload refresh, retry and partial empty results. Check desktop/mobile preview and parent actions in a browser.

### 7. Wrong vs Correct

Wrong: rely only on aborting fetch or interpolate raw server paths.

Correct: abort plus version guards, escape output, encode URL parameters and keep preview/parent controls independently accessible.

## Shared Directory Shortcuts

`web/shortcuts.js` exposes `window.createShortcuts` and owns the server snapshot,
request sequence, write-in-progress state and manager name drafts. `app.js`
provides navigation, URL and escaping helpers, then reports directory loading,
success or failure through `setDirectory` and calls `bindListing` after list
rendering. Keep ordinary directory navigation in `load`; shortcuts must not
duplicate history, search or preview state transitions.

See `../backend/directory-shortcuts-contract.md` for the API, limits and storage
contract. Read on initialization, window focus and opening management; do not
discard unsaved manager drafts. A write invalidates older reads, disables
duplicate submissions and publishes only the successful authoritative snapshot.
A 409 must force a fresh snapshot even with drafts present, retain those drafts,
and ask the user to retry with the new revision. Do not automatically replay it.
Errors outside the manager must be visible in the ordinary page, including on
mobile where the sidebar is hidden. Preserve a readable retry action.

Desktop uses a persistent sidebar; mobile uses a modal list and a separate
management dialog. Closing restores focus and selecting a shortcut closes the
mobile list before navigation. Folder bookmark controls are siblings of links,
never nested inside them. A failed bookmarked target keeps its favorite and
offers removal without requiring the directory to exist.

Run `node --test scripts/*.test.cjs`. Cover stale reads, failed writes, forced
conflict refresh with drafts, Unicode name validation and editing during focus
refresh. In a browser, verify list/manager controls, special paths, keyboard
closing, long names, shared devices, and narrow viewport overflow.
