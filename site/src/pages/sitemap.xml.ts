// /sitemap.xml: every built page that search engines may list. Pages that set `noindex` (the closed account pages,
// the 404) are left out by name below, since a static endpoint can't read another page's head.
import type { APIRoute } from "astro";
import { site } from "../copy/site.ts";
import { allDocs } from "../lib/docs.ts";

const EXCLUDED = new Set(["/404", "/signin", "/signup"]);

/** Routes from the files in src/pages: index.astro -> "/", how-it-works.astro -> "/how-it-works". */
export function routesFrom(files: string[]): string[] {
  return files
    .map((f) => f.replace(/^.*\/pages/, "").replace(/\.(astro|md|mdx|html)$/, "").replace(/\/index$/, "") || "/")
    .filter((r) => !EXCLUDED.has(r) && !/[[\]]/.test(r) && !r.split("/").some((s) => s.startsWith("_")))
    .sort();
}

export const GET: APIRoute = () => {
  const files = Object.keys(import.meta.glob("./**/*.{astro,md,mdx,html}"));
  // The docs pages come from one dynamic route, so they are listed from the docs themselves.
  const routes = [...routesFrom(files), ...allDocs.map((d) => `/docs/${d.slug}`)].sort();
  const urls = routes.map((r) => `  <url><loc>${new URL(r, site.url).href}</loc></url>`);
  const xml = `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.join("\n")}\n</urlset>\n`;
  return new Response(xml, { headers: { "Content-Type": "application/xml; charset=utf-8" } });
};
