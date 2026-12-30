# Markdown Reader Contract

## Scope / Trigger

Apply when changing standalone Markdown reading, local resource rewriting,
heading navigation, reading preferences, or file-preview entry URLs.

## Signatures

- `/markdown.html?path=<relative-file>#<heading-id>` opens a reader.
- Server-rendered Obsidian links use
  `<a data-wikilink="true" href="/markdown.html?path=...#...">`;
  the reader must not run document-relative URL resolution on these links.
- `GET /open?path=<library-relative-path>` is authenticated and redirects to
  the directory listing, Markdown reader, HTML reader, or file preview based
  on the target inside the browsing root. Browser redirects retain fragments.
- The file context menu opens images and PDFs directly through `/api/media`
  in a new tab. Markdown opens in the standalone reader.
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
- In the standalone reader, links to other documents, directories, files and
  HTTP(S) sites use a new tab with `noopener noreferrer`. Same-document links
  use the current tab. Local image links open the image modal.
- Generate stable, unique heading IDs for Chinese and duplicate headings.
  Desktop navigation marks the current section; mobile selection closes the
  collapsible directory. Preserve URL hashes and browser history.
- Parse `[[note]]`, `[[path/to/note|label]]` and `[[note#heading]]` in the
  backend Markdown inline parser. Escape link labels and URLs; never convert
  code spans, code blocks or existing link labels. Image embeds `![[image.png]]`
  produce safe images; non-image embeds and block references `#^...` remain
  source text. Ordinary Markdown links keep their existing resolution behavior.
- Wiki paths are literal filenames, not percent-encoded URI paths. Append
  `.md` for note targets when absent; supported image targets retain their
  extension and use `/api/media`. Paths with directories resolve from the nearest ancestor
  containing an `.obsidian` directory, discovered inside the browsing root.
  Bare filenames and explicit `./` or `../` references resolve from the note
  directory; without a vault marker, use the note directory. Never scan the
  whole vault to guess a short filename.
- A leading `/` in a WikiLink selects the vault root, or the browsing root
  when no vault marker exists; it never selects the host filesystem root.
- Wiki links to other documents open in a new tab in the standalone reader
  and in the same tab in file previews. A same-document Wiki link in the
  standalone reader becomes a hash link.
  Wiki heading fragments use the same normalization as `headingID`; duplicate
  titles target the first matching heading.
  [Earlier WikiLink implementation](../../workspace/zhangjianyong/journal-1.md#session-17-markdown-双链修复及本地部署).
- Wiki image links and embeds use `data-wikiimage="true"` and a root-bound
  `/api/media?path=...` URL. `web/markdown-images.js` owns shared resource
  resolution and image viewing in both standalone and detail previews. Never
  resolve these marked URLs against the document directory a second time.
- Images and local image links open an accessible modal with zoom/reset,
  pointer pan/pinch, original-image link and Escape/close controls. Closing
  restores focus and page position. Keep unavailable images visibly explained.
- Standalone HTML uses `html.markdown-reader-root`; override shared root
  `overflow-x:hidden` with `clip` on html/body so desktop sticky TOC follows
  page scrolling. Keep TOC height bounded with its own overflow. Do not apply
  this override to the file browser. Mobile TOC stays collapsible.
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
| Missing image | Visible failure text including useful alt text, including modal failure |
| Wiki PNG/JPEG image target | Retain image extension, authenticated media URL; click opens modal |
| Image modal close | Restore trigger focus and page position |
| Missing file or directory | Visible error in the destination tab |
| Wiki path outside browsing root or unsafe scheme | Disabled text, no active navigation |
| Wiki filename includes Chinese, spaces or literal `%` | Encode the final query once; preserve the filename |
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

Run `node --test scripts/markdown.test.cjs scripts/markdown-images.test.cjs scripts/routing.test.cjs` for path
resolution, invalid references, heading uniqueness, preferences, encoded URLs,
new-tab links, initial preview selection and stale-request handling. Test desktop and mobile
layouts, copy outcomes, theme changes, image loading, cross-document hashes
and history in a browser against a newly built binary (assets are Go-embedded).
Run `go test -race ./...` for WikiLink parsing, vault discovery, output escaping,
code exclusions, traversal/symlink boundaries and preview integration. Verify
real index links and preview-to-reader navigation with browser back on mobile
and desktop.

## Wrong vs Correct

Wrong: concatenate a Markdown-relative image URL with the reader page URL, or
set a global `.markdown-body` layout rule to fix the standalone page.

Correct: resolve within the library, use encoded authenticated media URLs,
and scope standalone layout to `.markdown-reader`.

Wrong: resolve `[[项目/游戏/计划]]` against the index directory, doubling
`项目/游戏`, or rewrite a server-generated reader URL a second time.

Correct: resolve the WikiLink against its vault root, encode the final reader
query once, and preserve its marked URL in the standalone reader.

Wrong: append `.md` to `[[资源/概念稿.png]]`, or give html/body
`overflow-x:hidden` while expecting page-relative sticky navigation.

Correct: preserve supported image extensions, serve through `/api/media`,
and use reader-scoped `overflow-x:clip` to preserve the page scroll ancestor.
