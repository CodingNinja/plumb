// /appcast.xml: the feed the Mac app's updater (Sparkle) reads to learn whether a newer Plumb is ready.
// Built from src/lib/release.json; an empty list is a valid feed with nothing in it.
import type { APIRoute } from "astro";
import { site } from "../copy/site.ts";
import { buildAppcast, releases, isSigned } from "../lib/release.ts";

export const GET: APIRoute = () => {
  for (const r of releases.filter((r) => !isSigned(r))) {
    console.warn(`appcast: release ${r.version} has no update signature yet, so it is left out of /appcast.xml and /download.`);
  }
  return new Response(buildAppcast(releases, site), { headers: { "Content-Type": "application/xml; charset=utf-8" } });
};
