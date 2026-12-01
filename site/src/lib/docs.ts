// The documentation pages: every Markdown file in the repository's docs/ folder, rendered at /docs/<slug>. The
// files stay where they are (one copy, read on GitHub and here); scripts/repo-docs-plugin.mjs gives each one its
// title, summary and working links.
import type { MarkdownInstance } from "astro";
import { docs as c } from "../copy/docs.ts";

type Front = { title?: string; summary?: string };
const files = import.meta.glob<MarkdownInstance<Front>>("../../../docs/**/*.md", { eager: true });

export interface Doc {
  /** Route under /docs, e.g. "adr/adr-0001-record-architecture-decisions". */
  slug: string;
  /** Path from the repository root, e.g. "docs/ARCHITECTURE.md", for the GitHub links. */
  path: string;
  title: string;
  summary: string;
  Content: MarkdownInstance<Front>["Content"];
}

// A match ending in "/" takes a whole folder ("adr/"); any other match is one page.
const matches = (m: string, slug: string) => slug === m || (m.endsWith("/") && slug.startsWith(m));
const groupOf = (slug: string) => {
  const i = c.groups.findIndex((g) => g.match.some((m) => matches(m, slug)));
  return i < 0 ? c.groups.length - 1 : i;
};
const rankOf = (slug: string) => {
  const match: readonly string[] = c.groups[groupOf(slug)]?.match ?? [];
  const i = match.findIndex((m) => matches(m, slug));
  return i < 0 ? match.length : i;
};

export const allDocs: Doc[] = Object.entries(files)
  .map(([key, md]) => {
    const path = key.replace(/^(\.\.\/)+/, "");
    const slug = path.replace(/^docs\//, "").replace(/\.md$/i, "").toLowerCase();
    return {
      slug,
      path,
      title: md.frontmatter.title ?? slug,
      summary: c.summaries[slug] ?? md.frontmatter.summary ?? "",
      Content: md.Content,
    };
  })
  // An index or readme in docs/ would collide with /docs itself; the index page lists the folder instead.
  .filter((d) => !/(^|\/)(index|readme)$/.test(d.slug))
  .sort((a, b) => groupOf(a.slug) - groupOf(b.slug) || rankOf(a.slug) - rankOf(b.slug) || a.title.localeCompare(b.title));

/** The docs in their groups, in order; empty groups are left out. */
export const grouped = c.groups
  .map((g, i) => ({ id: g.id, title: g.title, docs: allDocs.filter((d) => groupOf(d.slug) === i) }))
  .filter((g) => g.docs.length > 0);
