// Draws the social card (public/social.jpg, 1200 x 630) from the copy and the tokens: the icon and the name on the
// navy ground, the tagline in brand-paper serif, one brass hairline. Run `npm run social` when the words or the icon
// change, then commit the image. Needs Chrome or Playwright's Chromium, and ImageMagick to compress.
import { execFileSync } from "node:child_process";
import { readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { launch } from "./browser.mjs";
import { site } from "../src/copy/site.ts";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const tokensCss = readFileSync(join(root, "src/styles/tokens.css"), "utf8");
const icon = `data:image/png;base64,${readFileSync(join(root, "design-system/assets/plumb-icon-512.png")).toString("base64")}`;
const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;");

const html = `<!doctype html><html><head><meta charset="utf-8"><style>${tokensCss}
@media (prefers-color-scheme: dark) { :root { color-scheme: light; } }
html, body { margin: 0; width: 1200px; height: 630px; }
body { background: linear-gradient(135deg, var(--brand-navy), var(--brand-indigo-ink)); color: var(--brand-paper);
  font-family: var(--font-sans); display: flex; flex-direction: column; justify-content: center; padding: 0 96px; box-sizing: border-box; position: relative; }
.line { position: absolute; top: 0; bottom: 0; left: 1008px; width: 1px; background: var(--brand-brass); }
.brand { display: flex; align-items: center; gap: 20px; font: 600 44px/52px var(--font-serif); }
.brand img { width: 88px; height: 88px; }
h1 { margin: 48px 0 0; font: 600 76px/82px var(--font-serif); letter-spacing: -0.6px; max-width: 820px; text-wrap: balance; }
</style></head><body><div class="line"></div><div class="brand"><img src="${icon}" alt="">${esc(site.name)}</div><h1>${esc(site.tagline)}</h1></body></html>`;

const browser = await launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1, colorScheme: "light" });
await page.setContent(html, { waitUntil: "load" });
const raw = join(root, ".render/social-raw.png");
execFileSync("mkdir", ["-p", join(root, ".render")]);
await page.screenshot({ path: raw });
await browser.close();
// JPEG: the navy gradient bands badly in an 8-bit PNG and is over the 60 KB image budget as a full-colour one.
const out = join(root, "public/social.jpg");
execFileSync("magick", [raw, "-strip", "-quality", "86", "-sampling-factor", "4:2:0", "-interlace", "JPEG", out]);
console.log(`social: public/social.jpg ${statSync(out).size} bytes`);
