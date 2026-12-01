// Shared by the proof scripts (render, a11y): build the site into .render/dist and serve it on a free local port.
// The server answers like the real host: /route serves route.html, and anything missing gets the 404 page.
import { execFileSync } from "node:child_process";
import { createServer } from "node:http";
import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, extname, join } from "node:path";
import { fileURLToPath } from "node:url";

export const root = join(dirname(fileURLToPath(import.meta.url)), "..");

const TYPES = {
  ".html": "text/html; charset=utf-8", ".css": "text/css", ".js": "text/javascript", ".png": "image/png", ".webp": "image/webp",
  ".avif": "image/avif", ".jpg": "image/jpeg", ".ico": "image/x-icon", ".svg": "image/svg+xml", ".xml": "application/xml",
  ".txt": "text/plain", ".webmanifest": "application/manifest+json",
};

/** Builds (with the component showcase when `showcase`) and serves the site. Returns its base URL and a close(). */
export async function buildAndServe({ showcase = true } = {}) {
  const dist = join(root, ".render/dist");
  execFileSync("node", ["scripts/tokens.mjs"], { cwd: root, stdio: "inherit" });
  execFileSync("npx", ["astro", "build", "--outDir", dist], {
    cwd: root, stdio: ["ignore", "ignore", "inherit"], env: { ...process.env, ...(showcase ? { SITE_SHOWCASE: "1" } : {}) },
  });
  const server = createServer((req, res) => {
    const path = decodeURI(new URL(req.url, "http://x").pathname);
    const candidates = [join(dist, path), `${join(dist, path)}.html`, join(dist, path, "index.html")];
    const file = candidates.find((c) => existsSync(c) && statSync(c).isFile());
    if (!file) {
      res.writeHead(404, { "Content-Type": "text/html" });
      res.end(existsSync(join(dist, "404.html")) ? readFileSync(join(dist, "404.html")) : "");
      return;
    }
    res.writeHead(200, { "Content-Type": TYPES[extname(file)] ?? "application/octet-stream" });
    res.end(readFileSync(file));
  });
  await new Promise((r) => server.listen(0, "127.0.0.1", r));
  return { base: `http://127.0.0.1:${server.address().port}`, close: () => server.close() };
}

/** Every route of the real site, for the scripts that check all of them. */
export const ROUTES = ["/", "/how-it-works", "/privacy", "/early-access", "/signin", "/signup", "/404"];
