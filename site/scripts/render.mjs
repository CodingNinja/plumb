// Proof renders (BRIEF section 10). Builds the site with the component showcase into .render/dist, serves it, and
// writes PNGs to design/Renders/site/<task-id>/: each route at 1440, 1024, 768 and 390 px in light and dark,
// Increase Contrast in both schemes (1440 and 390), 320 px, 200% zoom, script off, print, the phone menu open and
// the first keyboard focus. It prints the tab order of each page and any page that scrolls sideways.
//
//   npm run render -- <task-id> [/route ...] [--only <regex>]      (no routes: every page and /showcase)
//   e.g. npm run render -- site-06 / /how-it-works --only '1440-(light|dark)$'
import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { launch } from "./browser.mjs";
import { buildAndServe, root, ROUTES } from "./serve.mjs";

const argv = process.argv.slice(2);
const onlyAt = argv.indexOf("--only");
const only = onlyAt >= 0 ? new RegExp(argv.splice(onlyAt, 2)[1]) : null;
const [id, ...args] = argv;
if (!id) {
  console.error("render: give a task id, e.g. npm run render -- site-01 / /showcase");
  process.exit(2);
}
const routes = args.length ? args : [...ROUTES, "/showcase"];
const outDir = join(root, "..", "design/Renders/site", id);
mkdirSync(outDir, { recursive: true });

const server = await buildAndServe();
const base = server.base;
const slug = (r) => (r === "/" ? "home" : r.replace(/^\//, "").replace(/\//g, "-"));

const browser = await launch();
const problems = [];
const shot = async (route, name, { width, scheme = "light", contrast, js = true, media, zoom = 1, before } = {}) => {
  if (only && !only.test(name)) return;
  // 200% zoom is a window half as wide in CSS pixels, drawn at twice the density.
  const ctx = await browser.newContext({
    viewport: { width: Math.round(width / zoom), height: Math.round(900 / zoom) },
    deviceScaleFactor: zoom, colorScheme: scheme, javaScriptEnabled: js, ...(contrast ? { contrast } : {}),
  });
  const page = await ctx.newPage();
  page.on("console", (m) => { if (m.type() === "error" || m.type() === "warning") problems.push(`${route} ${name}: console ${m.type()}: ${m.text()}`); });
  page.on("pageerror", (e) => problems.push(`${route} ${name}: page error: ${e.message}`));
  await page.goto(base + route, { waitUntil: "load" });
  // A full-page shot never scrolls, so lazy images further down would stay empty: load them as a reader would.
  await page.evaluate(async () => {
    const lazy = [...document.querySelectorAll('img[loading="lazy"]')];
    for (const img of lazy) img.loading = "eager";
    await Promise.all(lazy.map((img) => (img.complete ? null : new Promise((r) => { img.onload = img.onerror = r; }))));
  });
  if (media) await page.emulateMedia({ media });
  if (before) await before(page);
  const file = join(outDir, `${slug(route)}-${name}.png`);
  await page.screenshot({ path: file, fullPage: !before });
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  if (overflow > 0) problems.push(`${slug(route)}-${name} scrolls sideways by ${overflow}px`);
  await ctx.close();
  return file;
};

for (const route of routes) {
  for (const width of [1440, 1024, 768, 390]) for (const scheme of ["light", "dark"]) await shot(route, `${width}-${scheme}`, { width, scheme });
  for (const width of [1440, 390]) for (const scheme of ["light", "dark"]) await shot(route, `${width}-${scheme}-contrast`, { width, scheme, contrast: "more" });
  await shot(route, "320-light", { width: 320 });
  await shot(route, "1440-light-zoom200", { width: 1440, zoom: 2 });
  await shot(route, "1440-light-noscript", { width: 1440, js: false });
  await shot(route, "390-light-noscript", { width: 390, js: false });
  await shot(route, "1440-print", { width: 1440, media: "print" });
  await shot(route, "390-light-menu", { width: 390, before: (p) => p.click("summary.site-menu__toggle") });
  await shot(route, "1440-light-focus", {
    width: 1440,
    before: async (p) => {
      const order = [];
      for (let i = 0; i < 60; i++) {
        await p.keyboard.press("Tab");
        const d = await p.evaluate(() => {
          const el = document.activeElement;
          if (!el || el === document.body || el.hasAttribute("data-render-seen")) return null;
          el.setAttribute("data-render-seen", "");
          const name = (el.getAttribute("aria-label") || el.textContent || "").replace(/\s+/g, " ").trim().slice(0, 50);
          return `${el.tagName.toLowerCase()}: ${name}`;
        });
        if (!d) break;
        order.push(d);
        if (i === 2) await p.screenshot({ path: join(outDir, `${slug(route)}-1440-light-focus-3rd.png`) });
      }
      console.log(`render: ${route} tab order: ${order.join(" | ")}`);
    },
  });
}
await browser.close();
server.close();
for (const p of problems) console.log(`render: ${p}`);
console.log(`render: wrote PNGs to ${outDir}${problems.length ? ` (${problems.length} problems above)` : ""}`);
