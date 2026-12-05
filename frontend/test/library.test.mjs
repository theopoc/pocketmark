import { before, after, test } from "node:test";
import assert from "node:assert/strict";
import { createServer } from "vite";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

let server, BookmarkCard;
before(async () => {
  server = await createServer({
    server: { middlewareMode: true },
    appType: "custom",
  });
  ({ BookmarkCard } = await server.ssrLoadModule(
    "/src/features/library/bookmarks.jsx",
  ));
});
after(async () => {
  await server?.close();
});

const link = {
  id: 7,
  title: "<img src=x onerror=alert(1)>",
  url: "https://example.com/a",
  description: "A saved page",
  tags: ["reference"],
  status: "ready",
  favorite: true,
};
function render(changes = {}, view = "list") {
  return renderToStaticMarkup(
    createElement(BookmarkCard, {
      link: { ...link, ...changes },
      model: {
        view,
        query: "query",
        activeTags: [],
        expandedTags: new Set(),
        ...changes.model,
      },
    }),
  );
}

test("React bookmark content remains literal and unsafe destinations stay absent", () => {
  const html = render({
    url: "javascript:alert(1)",
    searchSnippet: "<script>bad</script>\x1ematch\x1f",
  });
  assert.ok(!html.includes('href="javascript:'));
  assert.ok(!html.includes("<script>"));
  assert.ok(html.includes("&lt;img"));
  assert.ok(html.includes("<mark>match</mark>"));
});

test("both layouts preserve action names, identity and selected favorite state", () => {
  for (const view of ["list", "grid"]) {
    const html = render({}, view);
    assert.ok(html.includes('data-id="7"'));
    assert.ok(html.includes('data-focus-key="link:7:open"'));
    assert.ok(html.includes('aria-pressed="true"'));
    for (const label of [
      "Mark as read",
      "Edit bookmark",
      "Delete bookmark",
      "Visit original",
    ])
      assert.ok(html.includes(label));
  }
});

test("standalone files retain their label and have no original-site link", () => {
  const html = render({ type: "file", url: "pocketmark-file:123" });
  assert.ok(html.includes("Saved file"));
  assert.ok(!html.includes("Visit original"));
});

test("article tags expose each filter's selected state in both layouts", () => {
  for (const view of ["list", "grid"]) {
    const html = render(
      { tags: ["go", "reading"], model: { activeTags: ["go"] } },
      view,
    );
    assert.match(
      html,
      /aria-pressed="true" data-focus-key="link:7:tag:go"[^>]*><svg/,
    );
    assert.match(
      html,
      /aria-pressed="false" data-focus-key="link:7:tag:reading"[^>]*><span>#reading/,
    );
  }
});

test("capture badges name the waiting and active states explicitly", () => {
  const pending = render({ status: "pending" });
  assert.ok(pending.includes("Waiting to capture"));
  assert.doesNotMatch(pending, /queued/i);
  assert.ok(render({ status: "processing" }).includes("Saving…"));
});

test("capture status pairs every state with a label, tooltip and themed class", () => {
  const cases = [
    ["pending", "Waiting to capture", true],
    ["processing", "Saving…", true],
    ["ready", "Captured", false],
    ["failed", "Capture failed", false],
    [undefined, "Not captured", false],
    ["unknown", "Not captured", false],
  ];
  for (const [status, label, busy] of cases) {
    const html = render({ status });
    const kind = ["pending", "processing", "ready", "failed"].includes(status)
      ? status
      : "saved";
    const badge = html.match(
      new RegExp(
        `<span class="card-state ${kind}" title="([^"]+)"[^>]*>(.*?)</span>`,
      ),
    );
    assert.ok(badge, `badge for ${status}`);
    assert.ok(badge[1].length > 0);
    assert.ok(badge[2].endsWith(label), `label for ${status}`);
    assert.equal(badge[2].includes("status-spinner"), busy);
    assert.equal(badge[2].includes("status-still"), busy);
    assert.ok(!badge[2].includes("capture-indicator"));
  }
});
