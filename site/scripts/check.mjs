// The site gate's last step (BRIEF section 9): checks the built output in dist/ and the sources in src/.
//
//   node scripts/check.mjs
//
// Fails (exit 1) on: a size budget (BRIEF 5; sizes, not timings); a request to another origin; a literal colour
// outside src/styles/tokens.css; a page without exactly one h1, a title, a description or lang; an image without
// alt, width or height; visitor-facing text typed into src/components, src/islands or src/pages instead of
// src/copy; an internal link or fragment that does not resolve.
import { readFileSync, readdirSync, statSync, existsSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { dirname, join, relative, posix } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { parse as parseHtml } from "parse5";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const KB = 1024;

export const BUDGETS = {
  html: 30 * KB,
  css: 25 * KB,
  blockingJs: 0,
  js: 75 * KB,
  image: 60 * KB,
  // Product screenshots (public/enterprise/shots, photographs of the real app made by scripts/capture): the window at
  // 2x, lazy-loaded below the first screen, and opened larger on click.
  screenshot: 200 * KB,
};

/**
 * Astro's own island bootstrap: the inline classic scripts Astro writes once per page for <astro-island> and for each
 * client directive (decisions/site-02-preact-islands.md). They are not needed to read or use the page (the island's
 * HTML is complete without them) and fetch nothing, so they are exempt from the 0 KB render-blocking budget, but
 * still count towards the page's total. Matched by exact text against the installed runtime's prebuilt scripts, so
 * no other inline script can pass as one. If Astro moves these files, nothing is exempt and the gate fails loudly.
 */
export const ASTRO_BOOTSTRAP = new Set();
for (const f of ["server/astro-island.prebuilt.js", ...["idle", "load", "media", "only", "visible"].map((d) => `client/${d}.prebuilt.js`)]) {
  const file = join(root, "node_modules/@astrojs/runtime/dist/internal", f);
  if (!existsSync(file)) continue;
  const text = (await import(pathToFileURL(file).href)).default;
  if (typeof text === "string" && text.length > 0) ASTRO_BOOTSTRAP.add(text);
}

export const gz = (buf) => gzipSync(buf, { level: 9 }).length;
const fmt = (n) => `${(n / KB).toFixed(1)} KB`;

function walk(dir, out = []) {
  if (!existsSync(dir)) return out;
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else out.push(p);
  }
  return out;
}

// ---------- HTML helpers ----------

function* elements(node) {
  if (node.tagName) yield node;
  const kids = node.tagName === "template" && node.content ? node.content.childNodes : node.childNodes;
  for (const c of kids ?? []) yield* elements(c);
}
const attr = (el, name) => el.attrs?.find((a) => a.name === name)?.value;
const has = (el, name) => el.attrs?.some((a) => a.name === name) ?? false;
function text(node) {
  if (node.nodeName === "#text") return node.value;
  return (node.childNodes ?? []).map(text).join("");
}

/** True for a URL that leaves the site: an absolute http(s) URL or a protocol-relative one. */
export function isExternal(url) {
  return /^(?:[a-z][a-z0-9+.-]*:)?\/\//i.test(url.trim()) && !/^data:/i.test(url.trim());
}

/** URLs in a srcset. */
export function srcsetUrls(value) {
  return value
    .split(",")
    .map((s) => s.trim().split(/\s+/)[0])
    .filter(Boolean);
}

/** url(...) and @import targets in CSS. */
export function cssUrls(css) {
  const out = [];
  for (const m of css.matchAll(/url\(\s*(['"]?)([^'")]+)\1\s*\)/g)) out.push(m[2]);
  for (const m of css.matchAll(/@import\s+(['"])([^'"]+)\1/g)) out.push(m[2]);
  return out;
}

const REQUEST_RELS = new Set(["stylesheet", "preload", "modulepreload", "prefetch", "preconnect", "dns-prefetch", "icon", "apple-touch-icon", "manifest", "mask-icon"]);
const CLASSIC_JS = new Set(["", "text/javascript", "application/javascript"]);

/** Everything a page loads by itself, as [kind, url]. Navigation links and metadata URLs are not requests. */
export function pageRequests(doc) {
  const out = [];
  for (const el of elements(doc)) {
    const t = el.tagName;
    const push = (kind, v) => v && out.push([kind, v]);
    if (t === "script") push("script", attr(el, "src"));
    if (t === "link" && (attr(el, "rel") ?? "").split(/\s+/).some((r) => REQUEST_RELS.has(r))) push("link", attr(el, "href"));
    if (t === "img" || t === "source" || t === "video" || t === "audio" || t === "iframe" || t === "embed" || t === "track") {
      push(t, attr(el, "src"));
      for (const u of srcsetUrls(attr(el, "srcset") ?? "")) push(t, u);
      push(t, attr(el, "poster"));
    }
    if (t === "object") push("object", attr(el, "data"));
    if (t === "image" || t === "use") {
      const h = attr(el, "href") ?? attr(el, "xlink:href");
      if (h && !h.startsWith("#")) push(t, h);
    }
    if (t === "astro-island") {
      push("island", attr(el, "component-url"));
      push("island", attr(el, "renderer-url"));
      push("island", attr(el, "before-hydration-url"));
    }
    if (t === "style") for (const u of cssUrls(text(el))) push("css", u);
    const style = attr(el, "style");
    if (style) for (const u of cssUrls(style)) push("css", u);
  }
  return out;
}

/** Imports a built JS file makes (static and dynamic, relative or absolute). */
export function jsImports(code) {
  const out = new Set();
  for (const m of code.matchAll(/(?:import|export)\s*(?:[\w*{}\s,$]+from\s*)?["']([^"']+)["']/g)) out.add(m[1]);
  for (const m of code.matchAll(/import\(\s*["']([^"']+)["']\s*\)/g)) out.add(m[1]);
  return [...out];
}

// ---------- Built output ----------

function resolveRoute(dist, url) {
  const clean = decodeURI(url.split("#")[0].split("?")[0]);
  const p = join(dist, clean);
  const candidates = [p, `${p}.html`, join(p, "index.html")];
  if (clean === "/" || clean === "") candidates.unshift(join(dist, "index.html"));
  return candidates.find((c) => existsSync(c) && statSync(c).isFile()) ?? null;
}

function idsOf(doc) {
  const ids = new Set();
  for (const el of elements(doc)) {
    const id = attr(el, "id");
    if (id) ids.add(id);
    if (el.tagName === "a" && attr(el, "name")) ids.add(attr(el, "name"));
  }
  return ids;
}

export function checkDist(dist) {
  const failures = [];
  const warnings = [];
  const report = [];
  const pages = walk(dist).filter((f) => f.endsWith(".html"));
  if (pages.length === 0) failures.push(`No pages in ${dist}. Run the build first.`);
  const docs = new Map(pages.map((f) => [f, parseHtml(readFileSync(f, "utf8"))]));
  const jsCache = new Map();

  const jsSize = (file, seen) => {
    if (seen.has(file)) return 0;
    seen.add(file);
    if (!existsSync(file)) {
      failures.push(`${relative(dist, file)} is loaded but missing from the build.`);
      return 0;
    }
    const code = readFileSync(file);
    let total = jsCache.get(file) ?? gz(code);
    jsCache.set(file, total);
    for (const imp of jsImports(code.toString("utf8"))) {
      if (isExternal(imp)) continue; // reported as another origin below
      const target = imp.startsWith("/") ? join(dist, imp) : join(dirname(file), imp);
      if (/\.m?js$/.test(target)) total += jsSize(target, seen);
    }
    return total;
  };

  for (const [file, doc] of docs) {
    const rel = "/" + relative(dist, file).split("\\").join("/");
    const where = rel;
    const html = readFileSync(file);
    const htmlGz = gz(html);
    if (htmlGz > BUDGETS.html) failures.push(`${where}: HTML is ${fmt(htmlGz)} gzip, budget ${fmt(BUDGETS.html)}.`);

    // Metadata and structure.
    const all = [...elements(doc)];
    const htmlEl = all.find((e) => e.tagName === "html");
    if (!attr(htmlEl ?? {}, "lang")) failures.push(`${where}: <html> has no lang.`);
    const title = all.find((e) => e.tagName === "title");
    if (!title || !text(title).trim()) failures.push(`${where}: no <title>.`);
    const desc = all.find((e) => e.tagName === "meta" && attr(e, "name") === "description");
    if (!desc || !(attr(desc, "content") ?? "").trim()) failures.push(`${where}: no meta description.`);
    const h1s = all.filter((e) => e.tagName === "h1").length;
    if (h1s !== 1) failures.push(`${where}: ${h1s} h1 elements; a page has exactly one.`);
    for (const img of all.filter((e) => e.tagName === "img")) {
      const src = attr(img, "src") ?? "(no src)";
      for (const a of ["alt", "width", "height"]) if (!has(img, a)) failures.push(`${where}: <img src="${src}"> has no ${a}.`);
    }

    // CSS: inline <style> plus local stylesheets, in one place.
    let css = 0;
    const sheets = all.filter((e) => e.tagName === "link" && (attr(e, "rel") ?? "").split(/\s+/).includes("stylesheet"));
    for (const s of all.filter((e) => e.tagName === "style")) css += gz(Buffer.from(text(s)));
    for (const s of sheets) {
      const href = attr(s, "href") ?? "";
      if (isExternal(href)) continue;
      const f = resolveRoute(dist, href.startsWith("/") ? href : posix.join(posix.dirname(rel), href));
      if (f) css += gz(readFileSync(f));
    }
    if (sheets.length > 1) failures.push(`${where}: ${sheets.length} stylesheets; CSS is inlined or one file.`);
    if (css > BUDGETS.css) failures.push(`${where}: CSS is ${fmt(css)} gzip, budget ${fmt(BUDGETS.css)}.`);

    // JavaScript: blocking (classic scripts without async or defer, except Astro's island bootstrap) and the total a
    // page can load.
    let blocking = 0;
    let js = 0;
    const seen = new Set();
    for (const s of all.filter((e) => e.tagName === "script")) {
      const type = (attr(s, "type") ?? "").toLowerCase();
      const isModule = type === "module";
      if (!isModule && !CLASSIC_JS.has(type)) continue; // JSON and other data blocks
      const src = attr(s, "src");
      const size = src ? (isExternal(src) ? 0 : jsSize(join(dist, src.startsWith("/") ? src : posix.join(posix.dirname(rel), src)), seen)) : gz(Buffer.from(text(s)));
      if (!src) for (const imp of jsImports(text(s))) if (!isExternal(imp)) js += jsSize(join(dist, imp.startsWith("/") ? imp : posix.join(posix.dirname(rel), imp)), seen);
      js += size;
      if (!isModule && !has(s, "async") && !has(s, "defer") && !(!src && ASTRO_BOOTSTRAP.has(text(s)))) blocking += size || 1;
    }
    for (const isl of all.filter((e) => e.tagName === "astro-island")) {
      for (const a of ["component-url", "renderer-url", "before-hydration-url"]) {
        const u = attr(isl, a);
        if (u && !isExternal(u)) js += jsSize(join(dist, u), seen);
      }
    }
    if (blocking > BUDGETS.blockingJs) failures.push(`${where}: ${fmt(blocking)} of render-blocking JavaScript; budget 0 (use a module or defer).`);
    if (js > BUDGETS.js) failures.push(`${where}: JavaScript totals ${fmt(js)} gzip, budget ${fmt(BUDGETS.js)}.`);

    // Requests to other origins.
    for (const [kind, url] of pageRequests(doc)) {
      if (isExternal(url)) failures.push(`${where}: ${kind} request to another origin: ${url}`);
    }

    // Internal links and fragments.
    const linkish = [];
    for (const el of all) {
      if (el.tagName === "a" || el.tagName === "area") linkish.push(attr(el, "href"));
      if (el.tagName === "link" && attr(el, "rel") !== "canonical") linkish.push(attr(el, "href"));
    }
    for (const [, u] of pageRequests(doc)) linkish.push(u);
    for (const raw of linkish) {
      if (!raw || isExternal(raw) || /^(mailto|tel|data|javascript):/i.test(raw)) continue;
      const [path, frag] = raw.split("#");
      const abs = path === "" ? rel : path.startsWith("/") ? path : posix.join(posix.dirname(rel), path);
      const target = path === "" ? file : resolveRoute(dist, abs);
      if (!target) {
        failures.push(`${where}: link to ${raw} does not resolve.`);
        continue;
      }
      if (frag && target.endsWith(".html")) {
        const tdoc = docs.get(target) ?? parseHtml(readFileSync(target, "utf8"));
        if (!idsOf(tdoc).has(decodeURIComponent(frag))) failures.push(`${where}: link to ${raw}: no element with id "${frag}".`);
      }
    }

    report.push(`${where.padEnd(24)} html ${fmt(htmlGz).padStart(8)}   css ${fmt(css).padStart(8)}   js ${fmt(js).padStart(8)}   blocking js ${fmt(blocking).padStart(7)}`);
  }

  // Images, whichever page uses them.
  for (const f of walk(dist).filter((x) => /\.(png|jpe?g|webp|avif|gif|svg|ico)$/i.test(x))) {
    const size = statSync(f).size;
    const budget = /(^|\/)enterprise\/shots\//.test(relative(dist, f)) ? BUDGETS.screenshot : BUDGETS.image;
    if (size > budget) failures.push(`/${relative(dist, f)}: image is ${fmt(size)}, budget ${fmt(budget)}.`);
  }
  return { failures, warnings, report };
}

// ---------- Sources ----------

const HEX = /#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})(?![\w-])/g;
const COLOUR_FN = /\b(?:rgba?|hsla?|hwb|oklch|oklab|lab|lch)\(/g;

/** Literal colours in one source file's text, as "line: snippet". Fragment links (href="#abc") are not colours. */
export function colourLiterals(source) {
  const out = [];
  const lines = source.split("\n");
  lines.forEach((line, i) => {
    for (const m of line.matchAll(HEX)) {
      const before = line.slice(Math.max(0, m.index - 16), m.index);
      if (/(?:href|xlink:href|to)\s*=\s*["'{`]*$/.test(before)) continue;
      if (/[\w&#/-]$/.test(before)) continue; // part of a word, entity or URL
      out.push(`${i + 1}: ${line.trim().slice(0, 100)}`);
    }
    for (const _ of line.matchAll(COLOUR_FN)) out.push(`${i + 1}: ${line.trim().slice(0, 100)}`);
  });
  return out;
}

export const TEXT_ATTRS = new Set(["aria-label", "aria-description", "aria-roledescription", "aria-placeholder", "aria-valuetext", "title", "alt", "placeholder", "label", "summary", "content"]);
const NON_TEXT_COMPONENT_ATTRS = new Set(["class", "class:list", "style", "href", "src", "id", "slot", "bodyClass", "mainClass", "is:raw", "set:html", "set:text", "type", "name", "knockout", "intent", "variant", "tone", "mark", "align", "placement", "path"]);

/** Counts words in a run of text: at least four means it is a sentence a visitor reads. */
export function wordCount(s) {
  return (s.match(/[A-Za-z\u00C0-\u024F][A-Za-z\u00C0-\u024F'’-]*/g) ?? []).length;
}

/** Strings of more than three words in an Astro template: text, text-bearing attributes, and literal children. */
export async function astroStrings(source) {
  const { parse } = await import("@astrojs/compiler-rs");
  const { ast } = parse(source);
  const found = [];
  const nameOf = (n) => (n?.type === "JSXNamespacedName" ? `${n.namespace.name}:${n.name.name}` : n?.type === "JSXMemberExpression" ? "Member" : n?.name ?? "");
  const literals = (node, push) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach((n) => literals(n, push));
    if (node.type === "Literal" && typeof node.value === "string") push(node.value);
    if (node.type === "TemplateLiteral") push(node.quasis.map((q) => q.value?.cooked ?? q.value?.raw ?? "").join(" "));
    if (node.type === "JSXElement" || node.type === "JSXFragment") return visit(node);
    if (node.type === "CallExpression" && node.callee?.type === "Identifier" && node.callee.name === "Error") return;
    if (node.type === "NewExpression" || node.type === "ThrowStatement") return;
    for (const k of Object.keys(node)) if (k !== "type") literals(node[k], push);
  };
  const add = (s) => {
    const t = s.replace(/\s+/g, " ").trim();
    if (wordCount(t) > 3) found.push(t.slice(0, 90));
  };
  function visit(node) {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach(visit);
    if (node.type === "JSXElement") {
      const tag = nameOf(node.openingElement?.name);
      if (tag === "style" || tag === "script") return;
      const isComponent = /^[A-Z]/.test(tag) || tag === "Member";
      for (const a of node.openingElement?.attributes ?? []) {
        if (a.type !== "JSXAttribute") continue;
        const n = nameOf(a.name);
        const textual = TEXT_ATTRS.has(n) || (isComponent && !NON_TEXT_COMPONENT_ATTRS.has(n) && !n.startsWith("client:") && !n.startsWith("data-") && !n.startsWith("aria-describedby"));
        if (!textual) continue;
        if (a.value?.type === "Literal") add(String(a.value.value));
        else literals(a.value, add);
      }
      return visit(node.children);
    }
    if (node.type === "JSXText") return add(node.value);
    if (node.type === "JSXExpressionContainer") return literals(node.expression, add);
    if (node.type === "JSXFragment") return visit(node.children);
    for (const k of Object.keys(node)) if (k !== "type" && k !== "frontmatter") visit(node[k]);
  }
  visit(ast.body);
  return found;
}

/** The same for a React (.tsx/.jsx) file, inside JSX only. */
export async function jsxStrings(source, fileName = "x.tsx") {
  const ts = (await import("typescript")).default;
  const sf = ts.createSourceFile(fileName, source, ts.ScriptTarget.Latest, true, fileName.endsWith(".jsx") ? ts.ScriptKind.JSX : ts.ScriptKind.TSX);
  const found = [];
  const add = (s) => {
    const t = s.replace(/\s+/g, " ").trim();
    if (wordCount(t) > 3) found.push(t.slice(0, 90));
  };
  const literalsIn = (n) => {
    if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) return add(n.text);
    if (ts.isTemplateExpression(n)) add([n.head.text, ...n.templateSpans.map((s) => s.literal.text)].join(" "));
    if (ts.isJsxElement(n) || ts.isJsxSelfClosingElement(n) || ts.isJsxFragment(n)) return inJsx(n);
    if (ts.isNewExpression(n)) return;
    if (ts.isCallExpression(n)) {
      // Look inside callbacks (items.map(i => <li>…</li>)), not at string arguments (keys, ids, formats).
      for (const a of n.arguments) if (ts.isArrowFunction(a) || ts.isFunctionExpression(a)) literalsIn(a.body);
      return;
    }
    ts.forEachChild(n, literalsIn);
  };
  function inJsx(n) {
    if (ts.isJsxText(n)) return add(n.text);
    if (ts.isJsxAttribute(n)) {
      const name = n.name.getText(sf);
      const opening = n.parent.parent;
      const tag = opening.tagName.getText(sf);
      const isComponent = /^[A-Z]/.test(tag) || tag.includes(".");
      const reactNonText = new Set([...NON_TEXT_COMPONENT_ATTRS, "className", "key", "ref", "onClick", "onChange", "onSubmit", "htmlFor", "role"]);
      const textual = TEXT_ATTRS.has(name) || (isComponent && !reactNonText.has(name) && !name.startsWith("on") && !name.startsWith("data-"));
      if (!textual || !n.initializer) return;
      if (ts.isStringLiteral(n.initializer)) return add(n.initializer.text);
      return literalsIn(n.initializer);
    }
    if (ts.isJsxExpression(n)) return n.expression && literalsIn(n.expression);
    ts.forEachChild(n, inJsx);
  }
  const top = (n) => {
    if (ts.isJsxElement(n) || ts.isJsxSelfClosingElement(n) || ts.isJsxFragment(n)) return inJsx(n);
    ts.forEachChild(n, top);
  };
  top(sf);
  return found;
}

export async function checkSources(src) {
  const failures = [];
  for (const f of walk(src)) {
    const r = relative(src, f).split("\\").join("/");
    if (r === "styles/tokens.css" || r.startsWith("copy/") || /\.test\.[cm]?[jt]sx?$/.test(r)) continue;
    if (!/\.(astro|tsx?|jsx?|mjs|css|svg|html)$/.test(r)) continue;
    const source = readFileSync(f, "utf8");
    for (const hit of colourLiterals(source)) failures.push(`src/${r}:${hit}: literal colour; use a token from tokens.css.`);
    if (/^(components|islands|pages)\//.test(r)) {
      const strings = r.endsWith(".astro") ? await astroStrings(source) : /\.[jt]sx$/.test(r) ? await jsxStrings(source, f) : [];
      for (const s of strings) failures.push(`src/${r}: visitor-facing text "${s}" belongs in src/copy.`);
    }
  }
  return failures;
}

async function main() {
  const dist = join(root, "dist");
  const { failures, warnings, report } = checkDist(dist);
  failures.push(...(await checkSources(join(root, "src"))));
  console.log("check: built pages (gzip)");
  for (const line of report) console.log("  " + line);
  console.log(`  budgets: html ${fmt(BUDGETS.html)}, css ${fmt(BUDGETS.css)}, js ${fmt(BUDGETS.js)}, blocking js 0, image ${fmt(BUDGETS.image)}, product screenshot ${fmt(BUDGETS.screenshot)}, other origins 0`);
  for (const w of [...new Set(warnings)]) console.log(`WARN ${w}`);
  if (failures.length) {
    for (const f of [...new Set(failures)]) console.error(`FAIL ${f}`);
    console.error(`check: ${new Set(failures).size} problem(s).`);
    process.exit(1);
  }
  console.log("check: passed.");
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) await main();
