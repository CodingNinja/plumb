import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parse } from "parse5";
import { ASTRO_BOOTSTRAP, astroStrings, checkDist, colourLiterals, cssUrls, isExternal, jsImports, jsxStrings, pageRequests, srcsetUrls, wordCount } from "./check.mjs";

test("external URLs", () => {
  assert.equal(isExternal("https://example.com/a.js"), true);
  assert.equal(isExternal("//cdn.example.com/x"), true);
  assert.equal(isExternal("/icons/a.png"), false);
  assert.equal(isExternal("data:image/png;base64,AAA"), false);
});

test("requests a page makes, not links it offers", () => {
  const doc = parse(`<html><head><link rel="canonical" href="https://plumb.app/"><link rel="stylesheet" href="https://fonts.example/x.css"><style>.a{background:url(https://img.example/b.png)}</style></head>
    <body><a href="https://example.com">x</a><img src="/a.png" srcset="/a2.png 2x, https://img.example/c.png 3x"><script src="https://cdn.example/x.js"></script></body></html>`);
  const ext = pageRequests(doc).filter(([, u]) => isExternal(u)).map(([, u]) => u).sort();
  assert.deepEqual(ext, ["https://cdn.example/x.js", "https://fonts.example/x.css", "https://img.example/b.png", "https://img.example/c.png"]);
});

test("srcset, css urls and js imports", () => {
  assert.deepEqual(srcsetUrls("/a.png 1x, /b.png 2x"), ["/a.png", "/b.png"]);
  assert.deepEqual(cssUrls(`a{background:url("/x.png")} @import "y.css";`), ["/x.png", "y.css"]);
  assert.deepEqual(jsImports(`import{a as b}from"./c.js";import("./d.js");export*from"./e.js"`).sort(), ["./c.js", "./d.js", "./e.js"]);
});

test("colour literals are found; fragment links and ids are not colours", () => {
  assert.equal(colourLiterals(`.a { color: #fff; }`).length, 1);
  assert.equal(colourLiterals(`.a { color: rgba(0, 0, 0, 0.1); }`).length, 1);
  assert.equal(colourLiterals(`const c = "#1d1d1f";`).length, 1);
  assert.equal(colourLiterals(`<a href="#add">x</a> <a href={"#bad"}>`).length, 0);
  assert.equal(colourLiterals(`.a { background: color-mix(in srgb, var(--x) 10%, transparent); }`).length, 0);
  assert.equal(colourLiterals(`&#123; <use href="#m-fix-now"/>`).length, 0);
});

test("word counts", () => {
  assert.equal(wordCount("Get early access"), 3);
  assert.equal(wordCount("Plumb is a Mac app."), 5);
  assert.equal(wordCount("pl-button"), 1);
});

test("visitor text typed into an Astro template is found; copy expressions, classes and code are not", async () => {
  const src = `---
const x = "a frontmatter string with many words";
throw new Error("an error message for developers only");
---
<p>{copy.lead}</p>
<p>This sentence was typed into a component.</p>
<button aria-label="Close the menu now please">x</button>
<Signal word="Fix soon" help="A help sentence typed in here" class="pl-a pl-b pl-c pl-d" />
<div class:list={["one two three four"]}>{ok ? "Typed literal child with words" : null}</div>
<style>.a { b: c d e f; }</style>
<script>const s = "script text is not visitor text";</script>
{items.map((i) => <li>Typed inside a map callback here</li>)}`;
  const found = await astroStrings(src);
  assert.deepEqual(found.sort(), [
    "A help sentence typed in here",
    "Close the menu now please",
    "This sentence was typed into a component.",
    "Typed inside a map callback here",
    "Typed literal child with words",
  ]);
});

test("visitor text typed into JSX is found; code strings are not", async () => {
  const src = `export function A({ c }) {
  const label = "a constant outside jsx with words";
  fetch("/x", { headers: { "Content-Type": "application/json" } });
  return <div className="a b c d e" aria-label="Typed label with four words">
    {c.title}
    <p>Typed paragraph inside the island.</p>
    {items.map((i) => <li key={i}>Typed inside the map callback</li>)}
  </div>;
}`;
  const found = await jsxStrings(src);
  assert.deepEqual(found.sort(), ["Typed inside the map callback", "Typed label with four words", "Typed paragraph inside the island."]);
});

test("the built-output checks catch a page that breaks the rules", () => {
  const dir = mkdtempSync(join(tmpdir(), "site-check-"));
  mkdirSync(join(dir, "icons"));
  writeFileSync(join(dir, "icons/a.png"), Buffer.alloc(70 * 1024));
  writeFileSync(
    join(dir, "index.html"),
    `<!doctype html><html><head><title></title><script>var a=1</script></head><body><h1>a</h1><h1>b</h1>
     <img src="/icons/a.png"><a href="/missing">x</a><a href="/how-it-works">gone</a><a href="#nowhere">x</a>
     <script src="https://cdn.example/x.js"></script></body></html>`,
  );
  const { failures } = checkDist(dir);
  const has = (re) => assert.ok(failures.some((f) => re.test(f)), `expected ${re} in ${failures.join(" | ")}`);
  has(/no lang/);
  has(/no <title>/);
  has(/no meta description/);
  has(/2 h1 elements/);
  has(/has no alt/);
  has(/has no width/);
  has(/render-blocking JavaScript/);
  has(/another origin: https:\/\/cdn\.example/);
  has(/link to \/missing does not resolve/);
  has(/no element with id "nowhere"/);
  has(/image is 70\.0 KB/);
  // Every route is built now: a link to a page that is not in the output fails, whichever page it is.
  has(/link to \/how-it-works does not resolve/);
});

test("only Astro's own island bootstrap is exempt from the render-blocking budget", () => {
  assert.ok(ASTRO_BOOTSTRAP.size >= 2, "the installed Astro runtime's prebuilt island scripts were found");
  const [boot] = [...ASTRO_BOOTSTRAP];
  const page = (scripts) => `<!doctype html><html lang="en"><head><title>t</title><meta name="description" content="d"></head><body><h1>a</h1>${scripts}</body></html>`;
  const blocking = (html) => {
    const dir = mkdtempSync(join(tmpdir(), "site-check-"));
    writeFileSync(join(dir, "index.html"), html);
    return checkDist(dir).failures.filter((f) => /render-blocking/.test(f));
  };
  assert.deepEqual(blocking(page(`<script>${boot}</script>`)), []);
  assert.equal(blocking(page(`<script>${boot};var x=1</script>`)).length, 1, "an edited copy is not exempt");
  assert.equal(blocking(page(`<script>var x=1</script>`)).length, 1);
});
