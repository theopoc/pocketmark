# Pocketmark for Chrome

A personal, manually installed Chrome extension. It uses Pocketmark's native API;
no Linkwarden extension or service is involved. Requires Chrome 120 or newer.

## Install and connect

1. Open `chrome://extensions` and enable **Developer mode**.
2. Choose **Load unpacked**, then select this `extension/` directory. Alternatively,
   extract `pocketmark-extension-X.Y.Z.zip` and select the extracted folder.
3. In Pocketmark, sign in and open **Settings → API keys** and create a dedicated key with the **Editor** role.
4. Open the extension on a regular HTTP(S) page. Under **Connection settings**,
   enter the Pocketmark server origin and the key, then click **Connect**.
5. Approve access to that server. Chrome may close the popup while asking;
   reopen it to finish validation without re-entering the connection.

The key stays in this browser profile's local extension storage, never Chrome
Sync. It grants library access, not account/key administration or full backups.
To revoke it permanently, turn off the key in Pocketmark, then choose **Revoke**. Use HTTPS except on this computer (localhost or a loopback IP).
A task with pending files stays bound to its original server; retry or discard
that task before connecting to another server.

## Save and edit

Pin Pocketmark in Chrome’s toolbar to see its teal **p.** icon while browsing.
A green **✓** means the exact page URL is in your library. Once connected, the
extension uses Chrome’s `tabs` permission to check active HTTP(S) page URLs
against your Pocketmark server as you browse, including their query and fragment.
It skips automatic checks in Incognito. If your server cannot confirm a match,
the icon shows no checkmark.

The popup loads an existing bookmark for the exact URL, or starts a new one.
Edit its **title**, **collection** and **tags**. The save action stays visible
while the editor scrolls. **Connection** opens settings without losing the
current editor fields. Select nested collections or create
one under the root/current collection. Choose existing tags from suggestions or
type a new one and press Enter/Add; new tags are created on saving. Notes,
description, favorites and read status are preserved when updating a bookmark.
No library browser or bookmark synchronization is built into this extension.
Floccus can still synchronize browser bookmarks independently through WebDAV.

Open **Attach captures** and select any combination of these optional formats;
all start unchecked:

- **Rendered HTML**: a passive offline snapshot of the current rendered DOM.
- **Visible area**: PNG of the source tab's viewport.
- **Full page**: PNG of the current full rendered layout.
- **PDF**: print-layout PDF of the current rendered page.

Captures can contain private signed-in content visible in the source page.
Chrome's `debugger` permission is required at installation (Chrome does not allow
it as an optional permission). The extension attaches only to the tab you chose,
for capture/upload work, then detaches. Chrome may show its debugging indicator.
No persistent content script or automatic capture scans your browsing activity.
Pages open by themselves only during a [recapture](#recapture-failed-bookmarks) you start.

## Recapture failed bookmarks

When your server could not capture some bookmarks, the popup shows **Failed
captures** with their number. **Recapture in Chrome** opens those pages one at a
time in a separate window, saves a Rendered HTML copy of each, then closes the
tab. The bookmark becomes **Captured** and its text searchable. A missing
title or description is filled from the page; your own title, collection, tags
and notes are unchanged. Keep the window visible, because
Chrome can pause pages it hides.

Chrome asks for access to websites the first time. You can withdraw it later in
the extension's site access settings. The pages load with your signed-in
sessions, so copies can contain private content. You can close the popup and
keep saving other pages. **Stop**, or closing the window, ends the run; starting
again only takes the bookmarks that still have a failed capture.

A page is not saved when it answers with an HTTP error, redirects to another
website or the home page, asks you to sign in, or shows almost no text. It is
listed with the reason. Choose **Open**, get the article on screen (sign in or
pass the check), then reopen the popup on that tab and choose **Capture this
page**. These checks cannot recognize every wrong page, for example an error
page sent as a normal one.

## Progress, failures and manual retry

One background task runs at a time. You can close the popup while it works.
When saving finishes, the popup shows the result for 3.5 seconds after a
successful save or 8 seconds after a failed or partial save, then closes.
Click or use the keyboard in the popup to keep it open. If a capture fails
after the bookmark is saved, you can retry the capture from there.
A toast also remains visible on the source page when the browser permits it.
Reopen Pocketmark to inspect the result, retry failed items or discard pending
files. Reopening a completed save on the same page lets you edit the bookmark.
Keep the source tab open and on the same URL until acquisition finishes. After acquisition, uploads do not need that tab.
Closing Chrome interrupts work; reopening the popup marks it interrupted and
requires a manual retry, rather than silently resuming or recapturing.

The bookmark is saved even if captures fail. Successful attachments remain on
the server, and new captures append rather than replace previous attachments.
Failed uploads retain the exact captured files temporarily in IndexedDB in this
Chrome profile. **Retry failed items** resends those bytes, including after a
browser restart. A failed capture that produced no file needs the original page
open and is captured again on manual retry. Files are removed locally after a
successful upload or **Discard pending files**. Discard never deletes a bookmark
or an attachment already saved to Pocketmark. No scheduled retry/offline queue
runs, and unresolved work must be retried or discarded before another save.

Uploads use stable per-task filenames to detect an already accepted attachment
when its response was lost. Retrying a committed bookmark does not overwrite
later metadata edits in Pocketmark.

## Limits

- At most four pending local files, each at most 20 MiB (80 MiB total).
  Browser storage quota/eviction can still make a file unavailable.
- One save task at a time, plus at most one recapture. The server accepts one
  upload at a time; one it refuses as busy is sent again for a few seconds. The
  server's existing 32-attachment limit applies. Delete unwanted attachments in
  Pocketmark when that limit is reached.
- Full-page PNG is scaled to at most 16 megapixels and 16,384 pixels per axis,
  accounting for device pixel density. Visible screenshots remain viewport-only.
- HTML excludes scripts, frames, form controls and interactive content. External
  styles/images that cannot be read or embedded remain omitted. For an already
  displayed CDN image, capture can retry its HTTPS URL anonymously when the
  publisher permits CORS. These reads omit credentials and referrers and use
  a shared six-second and 4 MiB budget, with at most 1.5 MB per image. The server
  indexes text only when every image and stylesheet stays under 2 MB, so larger
  images are saved as WebP and larger stylesheets omitted. Lazy content not
  loaded in the tab is not synthesized. This is not a perfect site clone.
- Browser-internal pages, the Chrome Web Store, other extension pages and pages
  that disallow capture are unsupported. Existing DevTools/debugger sessions may
  prevent capture; close them and retry. Changes of URL during capture fail safely.
- Chrome is the target. Firefox, Safari and mobile extensions are not supported.

Build a manual ZIP without including tests or local files:

```sh
python3 extension/package.py /tmp/pocketmark-extension.zip
```

Run `make test-extension` for deterministic regressions. Actual browser observations
are recorded separately in [docs/REAL_CLIENTS.md](../docs/REAL_CLIENTS.md).

After rotating an API key, reconnect the extension with its new value.


The popup offers Dark and Light appearance in its header; the choice stays in
this browser. Dark retains its original palette. Collection creation shows an error when the server name limit is exceeded,
including with accented letters and emoji. Run `python3 scripts/sync_ui_assets.py`
to check shared assets. Use `--write` to refresh them. Regenerating the toolbar
PNGs from the app icon requires `rsvg-convert` from librsvg.

Connections require HTTPS, except HTTP on `localhost`, `127.0.0.0/8` or `[::1]`.
Existing remote HTTP connections must be replaced with the HTTPS server address
before saving or retrying captures; keys are never sent to those HTTP addresses.
