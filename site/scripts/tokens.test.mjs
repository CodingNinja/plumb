import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { cssValue, phoneOverride, themeBlocks, generate } from "./tokens.mjs";

test("an alias becomes a var()", () => {
  assert.equal(cssValue("{ds-signal-ok}"), "var(--ds-signal-ok)");
  assert.equal(cssValue("#ffffff"), "#ffffff");
  assert.equal(cssValue("12px"), "12px");
});

test("phone sizes are read from usage notes", () => {
  assert.deepEqual(phoneOverride("Scales down to 40/44 on phones."), { fontSize: "40px", lineHeight: "44px" });
  assert.deepEqual(phoneOverride("Between page sections on desktop; 72px on phones."), { value: "72px" });
  assert.equal(phoneOverride("Card padding."), null);
  assert.equal(phoneOverride(undefined), null);
});

test("theme blocks only repeat what changes, and dark contrast restates everything dark or contrast changed", () => {
  const themes = ["light", "dark", "light-contrast", "dark-contrast"];
  const b = themeBlocks(
    [
      { name: "a", value: { light: "#111111", dark: "#222222", "light-contrast": "#111111", "dark-contrast": "#222222" } },
      { name: "b", value: { light: "#333333", dark: "#333333", "light-contrast": "#444444", "dark-contrast": "#333333" } },
      { name: "c", value: { light: "#555555", dark: "#555555", "light-contrast": "#555555", "dark-contrast": "#555555" } },
      { name: "d", value: "{a}" },
    ],
    themes,
  );
  assert.deepEqual(b.light.map((p) => p[0]), ["a", "b", "c", "d"]);
  assert.deepEqual(b.dark, [["a", "#222222"]]);
  assert.deepEqual(b["light-contrast"], [["b", "#444444"]]);
  assert.deepEqual(b["dark-contrast"], [
    ["a", "#222222"],
    ["b", "#333333"],
  ]);
});

test("the real tokens generate every name, the four themes and the type classes", () => {
  const json = JSON.parse(readFileSync(new URL("../design-system/tokens.json", import.meta.url), "utf8"));
  const css = generate(json);
  for (const t of json.color.tokens) assert.ok(css.includes(`--${t.name}:`), t.name);
  for (const t of json.spacing.tokens) assert.ok(css.includes(`--${t.name}:`), t.name);
  assert.ok(css.includes("@media (prefers-color-scheme: dark)"));
  assert.ok(css.includes("@media (prefers-contrast: more) and (prefers-color-scheme: dark)"));
  assert.ok(css.includes("@media (prefers-reduced-motion: reduce)"));
  assert.ok(css.includes(".t-web-display {"));
  assert.ok(css.includes("--font-serif:"));
});
