// Astro 7 Markdown (Sätteri) plugin. Turns the repository's docs/*.md files into site pages (src/lib/docs.ts, /docs/*). Only files under docs/ are
// touched. For each one:
// - the first "# Title" becomes the page title (frontmatter.title) and leaves the body, since the page prints its own h1;
// - the first paragraph becomes frontmatter.summary, the fallback for the docs index and the meta description;
// - relative links work on the site: one to another docs/*.md file goes to that page, anything else in the
//   repository goes to the file on GitHub (config/public-site.json names the repository and branch).
import { readFileSync } from "node:fs";
import { dirname, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const docsRoot = resolve(repoRoot, "docs");
const { github } = JSON.parse(readFileSync(resolve(repoRoot, "config/public-site.json"), "utf8"));

/** docs/adr/ADR-0001-x.md -> "adr/adr-0001-x": the page's route under /docs. */
export const slugOf = (pathFromDocs) => pathFromDocs.split(sep).join("/").replace(/\.md$/i, "").toLowerCase();

const inside = (p, root) => p.startsWith(root + sep);

/** A relative link in docs/<file> as the site should print it. Absolute URLs and #fragments pass through. */
export function siteHref(url, fromFile) {
  if (!url || url.startsWith("#") || url.startsWith("//") || /^[a-z][a-z0-9+.-]*:/i.test(url)) return url;
  const at = url.indexOf("#");
  const path = at < 0 ? url : url.slice(0, at);
  const hash = at < 0 ? "" : url.slice(at);
  const target = resolve(dirname(fromFile), path);
  if (inside(target, docsRoot) && /\.md$/i.test(target)) return `/docs/${slugOf(relative(docsRoot, target))}${hash}`;
  const rel = relative(repoRoot, target).split(sep).join("/");
  return `https://github.com/${github.repo}/blob/${github.branch}/${rel}${hash}`;
}

/**
 * A Sätteri plugin entry (Astro 7's Markdown processor): a factory that joins the pipeline for files under docs/ only.
 */
export default function repoDocsPlugin(ctx) {
  const from = ctx.fileURL && fileURLToPath(ctx.fileURL);
  if (!from || !inside(resolve(from), docsRoot)) return null;
  let titled = false;
  let summarised = false;
  const front = (c) => {
    c.data.astro ??= {};
    return (c.data.astro.frontmatter ??= {});
  };
  const relink = (node, c) => {
    const url = siteHref(node.url, from);
    if (url !== node.url) c.replaceNode(node, { ...node, url });
  };
  return {
    name: "plumb-repo-docs",
    heading(node, c) {
      if (node.depth !== 1 || titled) return;
      titled = true;
      front(c).title ??= c.textContent(node).trim();
      c.removeNode(node);
    },
    paragraph(node, c) {
      if (summarised) return;
      summarised = true;
      front(c).summary ??= c.textContent(node).replace(/\s+/g, " ").trim();
    },
    link: relink,
    definition: relink,
  };
}
