// "Documentation" words. The pages themselves are the Markdown files in the repository's docs/ folder (rendered by
// src/lib/docs.ts); these are the sentences around them: the index, the groups and a one-line summary per page.
export const docs = {
  meta: {
    title: "Plumb documentation",
    description: "How to lay out a project so Plumb reads it well, and how Plumb itself is built.",
  },
  title: "Documentation",
  lead: "How to lay out a project so Plumb reads it well, and how Plumb itself is built. Every page here is a file in the docs folder of Plumb's repository on GitHub.",
  navLabel: "Documentation pages",
  allDocs: "All documentation",
  // Groups, in order. A page lands in the first group whose `match` its slug starts with; the last group catches the rest.
  groups: [
    { id: "use", title: "Using Plumb", match: ["plumb-ready-repository"] },
    { id: "built", title: "How Plumb is built", match: ["architecture", "adr/"] },
    { id: "more", title: "More pages", match: [] as string[] },
  ],
  // Summaries by slug. A page without one shows its first paragraph.
  summaries: {
    "plumb-ready-repository":
      "What a project looks like when Plumb reads it well: where documents go, how to name what you plan to build, and what helps AI agents.",
    architecture:
      "The map of the code: the Mac app, the background service, the command line, and the rules every part follows.",
    "adr/adr-0001-record-architecture-decisions":
      "Why every decision is its own file, with the reasoning kept next to it.",
  } as Record<string, string>,
  github: {
    title: "On GitHub",
    items: [
      {
        title: "Build Plumb from source",
        summary: "What your Mac needs and the commands that build and test Plumb.",
        path: "README.md",
        hash: "#build",
      },
      {
        title: "Browse the code",
        summary: "The Mac app, the background service, the command line and every decision, in one repository.",
        path: "",
        hash: "",
      },
    ],
  },
  page: {
    source: "This page is {path} in Plumb's repository.",
    view: "View on GitHub",
    edit: "Suggest a change",
    back: "All documentation",
  },
} as const;
