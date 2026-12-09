import { before, after, test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createServer } from "vite";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

// Password managers such as Bitwarden offer TOTP autofill on a field marked
// autocomplete="one-time-code", but refuse it when the field's label or the
// text beside it mentions a recovery or backup code. Keep those words in
// descriptions outside the field's own container.
const disqualifying = /recovery|backup/i;

let server, LoginView, AccountPanels;
before(async () => {
  server = await createServer({
    server: { middlewareMode: true },
    appType: "custom",
  });
  ({ LoginView } = await server.ssrLoadModule(
    "/src/components/login-view.jsx",
  ));
  ({ AccountPanels } = await server.ssrLoadModule(
    "/src/features/settings/account-panels.jsx",
  ));
});
after(async () => {
  await server?.close();
});

const text = (html) => html.replace(/<[^>]*>/g, " ");

function oneTimeCodeFields(html) {
  const fields = [];
  for (const match of html.matchAll(/<input\b[^>]*>/g)) {
    if (!/autocomplete="one-time-code"/i.test(match[0])) continue;
    const id = match[0].match(/\bid="([^"]+)"/)[1];
    const label = html.match(
      new RegExp(`<label\\b[^>]*for="${id}"[^>]*>([\\s\\S]*?)</label>`),
    );
    assert.ok(label, `label for ${id}`);
    // The field's container, as scanned for text beside the field.
    const start = Math.max(
      html.lastIndexOf("<div", match.index),
      html.lastIndexOf("<form", match.index),
    );
    const rest = html.slice(match.index);
    const end = match.index + rest.search(/<\/(div|form)>/);
    const describedBy =
      match[0].match(/\baria-describedby="([^"]+)"/i)?.[1] ?? "";
    for (const ref of describedBy.split(/\s+/).filter(Boolean)) {
      assert.match(
        html,
        new RegExp(`\\bid="${ref}"`),
        `${id} describes ${ref}`,
      );
    }
    fields.push({
      id,
      describedBy,
      label: text(label[1]),
      container: text(html.slice(start, end)),
    });
  }
  return fields;
}

test("one-time code fields stay eligible for password manager TOTP autofill", () => {
  const fields = [
    ...oneTimeCodeFields(renderToStaticMarkup(createElement(LoginView))),
    ...oneTimeCodeFields(renderToStaticMarkup(createElement(AccountPanels))),
  ];
  const ids = fields.map((f) => f.id);
  for (const id of ["mfa-code", "mfa-manage-code", "mfa-manage-new-code"]) {
    assert.ok(ids.includes(id), id);
  }
  for (const field of fields) {
    assert.doesNotMatch(field.label, disqualifying, field.id);
    assert.doesNotMatch(field.describedBy, disqualifying, field.id);
    assert.doesNotMatch(field.container, disqualifying, field.id);
  }
});

test("the sign-in code label set at runtime avoids recovery wording", async () => {
  const source = await readFile(
    new URL("../src/application.js", import.meta.url),
    "utf8",
  );
  const assignment = source.match(
    /\$\("mfa-code-label"\)\.textContent =[^;]*;/,
  );
  assert.ok(assignment);
  assert.doesNotMatch(assignment[0], disqualifying);
});
