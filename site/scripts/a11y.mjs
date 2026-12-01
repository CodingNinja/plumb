// Accessibility proof (BRIEF section 6): runs axe-core on every page in the four themes (light, dark, and both under
// Increase Contrast) at 1440 and 390 px, and checks that under Reduce Motion nothing moves (no transition or animation
// of a transform or position longer than the reduced cross-fade). Not part of the gate: it needs a browser.
//
//   npm run a11y [-- /route ...]
// Exit 1 when axe reports a violation or something still moves under Reduce Motion.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { launch } from "./browser.mjs";
import { buildAndServe, ROUTES } from "./serve.mjs";

const routes = process.argv.slice(2).length ? process.argv.slice(2) : ROUTES;
const axeSource = readFileSync(createRequire(import.meta.url).resolve("axe-core/axe.min.js"), "utf8");
const server = await buildAndServe({ showcase: false });
const browser = await launch();
const found = new Map();
const note = (key, line) => { if (!found.has(key)) found.set(key, line); };

for (const route of routes) {
  for (const width of [1440, 390]) {
    for (const scheme of ["light", "dark"]) {
      for (const contrast of ["no-preference", "more"]) {
        const ctx = await browser.newContext({ viewport: { width, height: 900 }, colorScheme: scheme, contrast, reducedMotion: "reduce" });
        const page = await ctx.newPage();
        await page.goto(server.base + route, { waitUntil: "load" });
        await page.addScriptTag({ content: axeSource });
        const result = await page.evaluate(async () =>
          // eslint-disable-next-line no-undef
          axe.run(document, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"] } }),
        );
        const theme = `${width} ${scheme}${contrast === "more" ? " contrast" : ""}`;
        for (const v of result.violations) {
          for (const n of v.nodes) {
            note(`${route} ${v.id} ${n.target.join(" ")}`, `${route} [${theme}] ${v.id}: ${n.target.join(" ")}: ${n.failureSummary.replace(/\s+/g, " ").slice(0, 240)}`);
          }
        }
        const moving = await page.evaluate(() => {
          const out = [];
          const secs = (v) => Math.max(...v.split(",").map((s) => parseFloat(s) * (s.trim().endsWith("ms") ? 0.001 : 1)));
          for (const el of document.querySelectorAll("*")) {
            for (const pseudo of [null, "::before", "::after"]) {
              const cs = getComputedStyle(el, pseudo);
              const props = cs.transitionProperty;
              const moves = /all|transform|translate|rotate|scale|top|left|right|bottom|margin|height|width/.test(props);
              if (moves && secs(cs.transitionDuration) > 0.15) out.push(`${el.tagName.toLowerCase()}.${[...el.classList].join(".")}${pseudo ?? ""} transition ${props} ${cs.transitionDuration}`);
              if (cs.animationName !== "none" && cs.animationTimeline === "auto" && secs(cs.animationDuration) > 0.15) out.push(`${el.tagName.toLowerCase()}.${[...el.classList].join(".")}${pseudo ?? ""} animation ${cs.animationName} ${cs.animationDuration}`);
            }
          }
          return out;
        });
        for (const m of moving) note(`${route} motion ${m}`, `${route} [${theme}, Reduce Motion] moves: ${m}`);
        await ctx.close();
      }
    }
  }
}
await browser.close();
server.close();
for (const line of found.values()) console.log(`a11y: ${line}`);
console.log(found.size ? `a11y: ${found.size} problems on ${routes.length} pages` : `a11y: no problems on ${routes.length} pages (axe in 4 themes at 1440 and 390 px; Reduce Motion)`);
process.exit(found.size ? 1 : 0);
