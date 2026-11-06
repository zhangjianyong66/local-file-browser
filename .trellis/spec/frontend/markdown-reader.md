# Markdown Reader Contract

## Scope / Trigger

Apply when changing standalone Markdown reading, local resource rewriting,
heading navigation, reading preferences, or file-preview entry URLs.

## Signatures

- `/markdown.html?path=<relative-file>#<heading-id>` opens a reader.
- `/?path=<parent-directory>&file=<relative-file>` initially opens an existing
  file preview after the parent listing succeeds.
- Existing authenticated `/api/info`, `/api/preview`, `/api/media`, `/api/list`
  and `/api/download` routes remain the source of file access.
- `web/markdown.js` owns the standalone reader; reader styles in
  `web/style.css` are scoped to `.markdown-reader`.

## Contracts

- Insert only server-rendered safe Markdown HTML into the document body.
  Generate controls and resource URLs with escaped values or DOM APIs.
- The article uses page scrolling: override shared preview max-height,
  overflow and white-space. Code and tables scroll horizontally in their own
  containers; never apply reader layout to the browser's detail preview.
- Resolve local references from the document directory, decode each path
  segment once, normalize dot segments and encode resulting API query values.
  Leading `/` means the library root. Preserve heading fragments separately.
- Local images use `/api/media`; Markdown links open the reader in the same
  tab, directories open listings, other files reuse preview/download behavior.
  External HTTP(S) links use a new tab with `noopener noreferrer`.
- Generate stable, unique heading IDs for Chinese and duplicate headings.
  Desktop navigation marks the current section; mobile selection closes the
  collapsible directory. Preserve URL hashes and browser history.
- Reading theme and size live in localStorage key `file-browser-reader` as
  `{theme: 'light'|'dark'|'system', size: 'small'|'medium'|'large'}`. Default to
  system/medium; invalid or unavailable storage must not prevent reading.
- Highlight only supported explicit code languages within the size budget;
  copy the original text. Vendor browser dependencies locally with version,
  provenance and licenses in `web/reader-vendor.txt`; no runtime CDN dependency.
- Initial `file` selection must belong to the current directory and must not
  override a newer directory request. It is an initial preview hint, not a
  second persistent directory-routing state.

## Validation / Error Matrix

| Input or event | Behavior |
| --- | --- |
| Encoded Chinese, space, `#`, `%` in a filename | Decode once; encode API parameters without losing filename characters |
| Reference escapes library root, unsafe scheme or encoded separator | Disable local reference; never broaden backend access |
| Missing image | Visible failure text including useful alt text |
| Missing file or directory | Visible error, no silent download fallback |
| No headings / duplicate headings | Empty-directory message / distinct stable anchors |
| Unknown language or oversized code | Readable original code without highlighting |
| Clipboard denied or unavailable | Visible failure with manual-copy guidance |
| Storage unavailable | Current settings still work; reading continues |
| Preview exceeds 5 MiB | Explain limit and provide download |
| Login expires | Preserve existing authentication redirect behavior |

## Good / Base / Bad Cases

Good: `docs/start.md` references `../images/a%20%231.png`, producing library
path `images/a #1.png` served via the authenticated media endpoint.

Base: a heading-only hash stays within the current document.

Bad: a relative image is resolved against `/markdown.html` or a reader inherits
the detail preview's 500px internal scrolling area.

## Tests Required

Run `node --test scripts/markdown.test.cjs scripts/routing.test.cjs` for path
resolution, invalid references, heading uniqueness, preferences, encoded URLs,
initial preview selection and stale-request handling. Test desktop and mobile
layouts, copy outcomes, theme changes, image loading, cross-document hashes
and history in a browser against a newly built binary (assets are Go-embedded).

## Wrong vs Correct

Wrong: concatenate a Markdown-relative image URL with the reader page URL, or
set a global `.markdown-body` layout rule to fix the standalone page.

Correct: resolve within the library, use encoded authenticated media URLs,
and scope standalone layout to `.markdown-reader`.
