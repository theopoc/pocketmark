import { before, after, test } from "node:test";
import assert from "node:assert/strict";
import { createServer } from "vite";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

let server, TaggingPrompt, promptState;
before(async () => {
  server = await createServer({
    server: { middlewareMode: true },
    appType: "custom",
  });
  ({ TaggingPrompt, promptState } = await server.ssrLoadModule(
    "/src/features/settings/ai-tagging.jsx",
  ));
});
after(async () => {
  await server?.close();
});

const defaultPrompt = "Classify the article by topic.";

function render(props = {}) {
  return renderToStaticMarkup(
    createElement(TaggingPrompt, {
      prompt: "",
      defaultPrompt,
      max: 4000,
      disabled: false,
      busy: "",
      onSave() {},
      ...props,
    }),
  );
}

test("the default prompt fills the editor and cannot be reset again", () => {
  const html = render();
  assert.match(
    html,
    /<textarea[^>]*id="ai-prompt"[^>]*>Classify the article by topic\.<\/textarea>/,
  );
  assert.match(html, /placeholder="Classify the article by topic\."/);
  assert.match(html, /30 of 4000 characters/);
  assert.match(
    html,
    /<button[^>]*type="submit"[^>]*disabled=""[^>]*>Save prompt/,
  );
  assert.match(html, /<button[^>]*disabled=""[^>]*>Reset to default/);
});

test("a saved custom prompt is shown and can be reset", () => {
  const html = render({ prompt: "Prefer broad topics." });
  assert.match(html, />Prefer broad topics\.<\/textarea>/);
  assert.doesNotMatch(html, /<button[^>]*disabled=""[^>]*>Reset to default/);
  assert.match(html, /Pocketmark adds its own rules for the answer format/);
});

test("prompt state counts characters like the server and detects changes", () => {
  assert.deepEqual(promptState(" é😀 ", "", "x", 2), {
    length: 2,
    tooLong: false,
    dirty: true,
    custom: false,
  });
  assert.equal(promptState("abc", "", "x", 2).tooLong, true);
  assert.equal(promptState(" x\n", "", "x", 4000).dirty, false);
  assert.equal(promptState("Mine", "Mine", "x", 4000).dirty, false);
  assert.equal(promptState("Mine", "Mine", "x", 4000).custom, true);
});

test("an over-long draft cannot be saved and says so", () => {
  const html = render({ prompt: "x".repeat(12), max: 10 });
  assert.match(
    html,
    /12 of 10 characters<\/p><p id="ai-prompt-error" role="alert" class="form-error">Shorten the prompt to save it\./,
  );
  assert.match(html, /aria-invalid="true"/);
});
