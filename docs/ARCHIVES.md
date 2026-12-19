# Archives, attachments and manual backup

Pocketmark keeps the lightweight automatic HTML/text capture. Manual offline
preservation adds a passive HTML snapshot with embedded CSS, raster images and
fonts. It follows the same public-address DNS pinning as the basic capturer,
including redirects and every resource request. Resources are fetched one at a
time, with no browser process and no in-memory resource cache.

The automatic capture accepts HTML responses up to 2 MiB, with individual tokens
bounded to that same limit. Large inline scripts, styles and data attributes do
not prevent text extraction within this budget; scripts and styles are excluded
from indexed text. The original HTML stays available byte for byte. For the
article panel the worker also tries to save editorial raster images in a
separate reading copy. It considers up to 12 image positions and spends at most
eight seconds and 2 MiB on image downloads. The illustrated HTML must fit in
2 MiB, with up to 64 additional bytes for a charset declaration when the source
specifies its encoding in the HTTP headers. A missing image leaves the original
accessible. Existing bookmarks acquire these images on recapture.
Up to `POCKETMARK_CAPTURE_WORKERS` captures (default 2, at most 3) run at once,
at most one per URL host, so a large import of one site stays polite. Each
fetch ends within 90 seconds, inside its two-minute reservation. Bookmarks the
owner saves, edits or retries individually are captured before imports,
Floccus/XBEL sync and bulk recapture. Transient failures (timeouts, refused or
dropped connections, temporary DNS errors, HTTP 408, 425, 429 and 5xx gateway
or availability errors) are retried automatically after 1, 5, 30 and 120
minutes before the bookmark is marked failed; other failures fail at once. A
manual retry or URL change starts over immediately.
This server capture is separate from the browser extension's
attachments: a failed automatic capture does not remove successful HTML, image
or PDF uploads.

Manual offline preservation gives editorial images priority over page
decoration and stylesheets. It considers responsive and lazy image sources.
Limits are deliberate: 45 seconds per snapshot, 25 HTTP resource requests
including the main document, 2 MiB per response, 12 MiB total downloaded bytes,
and 20 MiB final HTML. Scripts, frames, embedded media, SVG and CSS `@import`
rules are omitted. The result includes `embedded` and `omitted` counters for
fetched resources; the counters do not enumerate structurally excluded elements.
Snapshots contain an offline CSP. Missing or oversized resources therefore stay
missing instead of loading from the network when the file is opened. Normal
links remain links to the original website. Interactive/JavaScript applications
need an HTML snapshot from the user's browser.

Each bookmark supports up to 32 attachments, each at most 20 MiB: PDF, PNG, JPEG,
GIF, WebP or HTML/SingleFile. Uploads are staged in the data directory and then
stored transactionally as 64 KiB PostgreSQL binary chunks. A failed upload rolls back; deleting
a bookmark or attachment cascades to its chunks. Downloads release the database
connection between chunks so slow clients do not monopolize it. Uploaded HTML is
indexed for search with a 256 KiB extracted-text limit and a 2 MiB individual HTML
token limit; a failed extraction leaves the original download intact and returns
an `X-Pocketmark-Warning` header. PDF/image OCR is not performed.

The library's **Upload file** action also creates a standalone document without
a website URL. Its opaque `pocketmark-file:` identifier is never fetched over the
network. Metadata and payload are committed together; interrupted uploads leave
no empty record. Full backups preserve standalone bytes; JSON preserves metadata
only, and HTML/XBEL browser exports exclude these records.

The structured reader API (`GET /api/links/{id}/reader`) retains headings,
paragraphs, lists, tables, code and safe links in an HTTP CSP sandbox. It omits
scripts, forms, styles and remote images. It accepts HTML archives up to 2 MiB
and returns up to 1 MiB of markup. Uploaded HTML takes priority over a basic
network capture.

| Endpoint | Behavior |
| --- | --- |
| `GET /api/links/{id}/archive?view=article` | Download the automatic illustrated reading copy, falling back to the original capture. Omit the query for the original. |
| `GET /api/links/{id}/assets` | List attachment metadata |
| `POST /api/files?name=document.pdf&collection=123` | Create standalone file and payload atomically; optional collection |
| `POST /api/links/{id}/assets?name=page.html` | Raw binary body with its MIME Content-Type; returns attachment metadata |
| `GET /api/assets/{assetId}` | Force-download original bytes |
| `GET /api/assets/{assetId}/view` | Inline image/PDF; HTML payload fetched by the isolated UI viewer, direct navigation downloads |
| `DELETE /api/assets/{assetId}` | Delete metadata and all chunks |
| `POST /api/links/{id}/preserve` | Create offline HTML; returns `{asset, embedded, omitted}` |
| `GET /api/links/{id}/reader?asset=123` | Sandboxed reader; `asset` is optional |
| `GET /api/backup` | Owner-only ZIP containing a consistent PostgreSQL dump and restore instructions |

Native attachment uploads, manual preservation, structured reader API requests and backup
share one work slot; standalone uploads share the import slot.
A competing operation on the same slot receives HTTP 409. Original downloads
always use attachment disposition.

The bookmark panel reconstructs the article in the browser from a saved HTML
copy of up to 20 MiB. It shows embedded images, diagrams, code and captions
without fetching remote media. When rich content is unavailable or exceeds the
reader's processing limits, the panel shows the bookmark's indexed text when
available. HTML, screenshot and PDF shortcuts show
which formats are available. A shortcut opens the latest saved copy of its
format, including standalone files. Earlier copies and original downloads are
available in the viewer. A basic HTML capture can also be opened when there is
no HTML attachment. PDF display uses the browser's native
viewer and may depend on browser settings.

Editorial sidebars and footnotes can contain essential examples. The article
panel preserves those alongside the main text and omits identified comment
threads, navigation and related-story widgets. Preformatted code retains
visible line breaks and omits hidden line numbers when copied. Saved content
depends on what the source returned at capture time. Pages populated by
JavaScript can be captured after rendering with the browser extension.

Server captures send Chrome's request headers and TLS handshake, because many
sites refuse clients they do not recognise as a browser. This does not run
JavaScript: a site that answers with a challenge page or CAPTCHA still fails or
saves the challenge, and is captured with the browser extension instead. The
extension can [recapture all failed bookmarks](../extension/README.md#recapture-failed-bookmarks)
in one run.

HTML previews retain saved styles and embedded images/fonts up to the full
20 MiB attachment limit, independently of the structured reader API's 2 MiB limit.
They use an opaque CSP sandbox with scripts, forms, frames and network resources
blocked. The parent shell’s `frame-src blob:` policy blocks network navigation from the nested frame, including navigation initiated by saved markup. Direct HTML `/view` responses use attachment disposition: rendering requires the integrated viewer. Missing resources
stay missing; this preserves the saved appearance, not live-site interactivity.
Preparation uses bounded byte copying and temporary disk files in the existing
single work slot; no browser process or resident cache is added. Closing the
viewer unloads its content. Untrusted HTML never gains the application's origin. The API does not upload to a third-party service.

Backup runs PostgreSQL's pg_dump against a consistent snapshot. The temporary SQL file lives in the application work directory. Reserve space for the dump including hex-encoded binary data. The ZIP contains uploaded originals, archives, metadata, account and API-key records and restore instructions. Sessions and recovery codes are excluded. Restore into an empty dedicated database while all application instances are stopped, preserve the server secret, then sign in and regenerate recovery codes. See the [backup guide](GUIDE.md) for commands.

HTML preview preparation deliberately does not parse or sanitize saved markup.
It copies at most 20 MiB through a bounded buffer to avoid memory amplification
from adversarial tags with many attributes. The nested opaque sandbox, parent
CSP and attachment disposition are mandatory security boundaries. Navigation,
scripts, forms and network resources remain blocked in the integrated viewer.
Downloaded originals remain untrusted files; opening them outside Pocketmark is
outside this boundary.

## Card thumbnails

Automatic HTML capture also tries the page's first `og:image` (falling back to
`twitter:image`). Relative URLs use the final page URL after redirects. The
optional image uses the same public-address DNS pinning and redirect filtering,
with a five-second deadline, a 512 KiB response limit and at most one million
pixels. JPEG and PNG are accepted; animated PNG, SVG and other formats are
omitted. Only image headers are decoded on the server. Image failure does not
fail HTML capture. Existing bookmarks obtain an image on their next capture.

Thumbnail bytes are a persistent PostgreSQL cache, committed with capture status.
There is no resident image map or background renderer. Recapture replaces the
cache; changing the URL or deleting the bookmark removes it. Full database
backups preserve it; metadata exports omit it. Disk use is at most 512 KiB per
cached bookmark (plus database overhead). This is optional preview metadata, not
an archive attachment.

Grid cards load thumbnails lazily from the authenticated
`GET /api/links/{id}/thumbnail` endpoint. List view does not initiate image loads.
Private HTTP caching uses ETag revalidation, so a recapture cannot leave a stale
image cached indefinitely. Missing or failed images leave the original card
layout. The original page remains the source of the preview's appearance.

## Bookmark site icons

When a wide list is visible, Pocketmark requests icons for its displayed bookmarks. The server reads the icon link from the saved HTML when available, falling back to `/favicon.ico` at the bookmark origin. It contacts the icon host named by the saved page, or the bookmark origin as a fallback, without using an icon lookup service; this reveals the server IP to that host. Fetches share capture’s public-address and redirect checks, have a five-second total deadline, a 128 KiB limit and at most two concurrent requests. PNG, JPEG, GIF and ICO are supported; SVG and unsupported or oversized images fall back to a neutral icon. Icons are not stored on the server; the authenticated browser caches successful responses privately for one hour. Files and narrow or grid views do not trigger icon requests. A failed request is retried once; later attempts occur when the list is refreshed.
