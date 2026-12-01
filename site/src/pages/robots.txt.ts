// /robots.txt: everything may be crawled; the closed pages carry their own noindex.
import type { APIRoute } from "astro";
import { site } from "../copy/site.ts";

export const GET: APIRoute = () =>
  new Response(`User-agent: *\nAllow: /\n\nSitemap: ${new URL("/sitemap.xml", site.url).href}\n`, {
    headers: { "Content-Type": "text/plain; charset=utf-8" },
  });
