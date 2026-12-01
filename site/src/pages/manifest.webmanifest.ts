// /manifest.webmanifest: name, icons and theme colours from the copy and the tokens.
import type { APIRoute } from "astro";
import { site } from "../copy/site.ts";
import { colour } from "../lib/tokens.ts";

export const GET: APIRoute = () =>
  new Response(
    JSON.stringify(
      {
        name: site.name,
        short_name: site.name,
        description: site.description,
        start_url: "/",
        scope: "/",
        display: "browser",
        background_color: colour("ds-bg-window", "light"),
        theme_color: colour("ds-bg-window", "light"),
        icons: [
          { src: "/icons/plumb-192.png", sizes: "192x192", type: "image/png" },
          { src: "/icons/plumb-512.png", sizes: "512x512", type: "image/png" },
        ],
      },
      null,
      2,
    ),
    { headers: { "Content-Type": "application/manifest+json" } },
  );
