// Astro 7 static site. Options checked against https://docs.astro.build/en/reference/configuration-reference/
// for the installed astro@7.4.x (see decisions/site-01-stack.md). Islands are written as React (imports from
// "react", JSX) and rendered by Preact through @astrojs/preact with compat: true, which aliases react and react-dom
// to preact/compat (https://docs.astro.build/en/guides/integrations-guide/preact/, @astrojs/preact@6.1.x): the
// React 19 runtime alone was 68.6 KB of the 75 KB page budget (decisions/site-02-preact-islands.md).
import { defineConfig } from "astro/config";
import preact from "@astrojs/preact";
import { site } from "./src/copy/site.ts";
import { satteri } from "@astrojs/markdown-satteri";
import repoDocsPlugin from "./scripts/repo-docs-plugin.mjs";

/** Dev tooling: SITE_SHOWCASE=1 adds /showcase, every component and variant, for the proof renders. */
function showcase() {
  return {
    name: "plumb-showcase",
    hooks: {
      "astro:config:setup": ({ injectRoute }) => {
        if (process.env.SITE_SHOWCASE === "1") injectRoute({ pattern: "/showcase", entrypoint: "./scripts/showcase/Showcase.astro" });
      },
    },
  };
}

export default defineConfig({
  site: site.url,
  output: "static",
  trailingSlash: "never",
  build: {
    // /how-it-works is served from how-it-works.html; no trailing-slash redirects.
    format: "file",
    // Every page's CSS goes into the page itself: no render-blocking stylesheet request (BRIEF 5).
    inlineStylesheets: "always",
  },
  // Classic HTML whitespace rules, so text and inline elements written on separate lines keep their spaces.
  compressHTML: true,
  devToolbar: { enabled: false },
  // The docs pages render the repository's docs/*.md in place (src/lib/docs.ts). Code blocks are plain, styled by
  // pl-prose from the tokens: a highlighter would write its own colours into the page.
  markdown: { syntaxHighlight: false, processor: satteri({ mdastPlugins: [repoDocsPlugin] }) },
  // The dev server may read ../docs and ../config, outside site/.
  vite: { server: { fs: { allow: [".."] } } },
  integrations: [preact({ compat: true }), showcase()],
});
