// Home page words, top to bottom. Written by the lead; builders place them and do not rewrite them.
export const home = {
  meta: {
    title: "Plumb: keep your repository's knowledge true",
    description:
      "AI coding tools write documents faster than anyone can check them. Plumb is a Mac app that checks them against your code and tells you when one stops being true.",
  },
  hero: {
    title: "Keep your repository's knowledge true.",
    lead: "AI coding tools write documents faster than anyone can check them. Plumb is a Mac app that checks them against your code and tells you, in plain words, when one stops being true.",
    primary: { label: "Get early access", href: "/early-access" },
    secondary: { label: "See how it works", href: "/how-it-works" },
    note: "For Mac. Your code never leaves it.",
  },
  // The words of the live example are in demo.ts.
  problem: {
    title: "Documents are cheap to write and hard to trust.",
    body: "A project built with AI tools fills up with documents: plans, notes, guides, three explanations of the same thing. Nobody is sure which one is right. Then the next AI tool reads them all and believes them.",
    examples: [
      "A guide describes a feature that was removed months ago.",
      "Two documents explain the same thing and disagree.",
      "A decision made in March sits in a notes file, and gets made again in June.",
    ],
  },
  does: {
    title: "What Plumb does",
    items: [
      {
        id: "finds",
        title: "It finds what has stopped being true",
        body: "Plumb reads every document and checks what it says against the code: the files it mentions, the functions it names, the links it follows. When one breaks, you get a single card that says what is wrong, where, why it matters and what fixed looks like.",
        note: "Every card shows its evidence. If Plumb can't point to the line, it doesn't show the card.",
        // Shown as a FindingCard (state Checked, solid outline).
        sample: {
          urgency: "Fix soon",
          urgencyHelp: "How much this matters: important. People or AI agents will be misled if it stays.",
          state: "Checked",
          stateHelp: "Plumb checked this directly in your files. It is not a guess.",
          title: "SETUP.md mentions a file that was deleted",
          body: "Line 18 tells readers to edit config/trim.toml. That file was deleted on 4 March. Anyone following it, a person or an AI agent, hits a dead end.",
          done: "Update or remove the mention. This card closes by itself.",
          evidence: [
            { kind: "File", text: "SETUP.md:18" },
            { kind: "Commit", text: "4c19e02" },
          ],
          actions: ["Show in document", "Copy fix for an AI agent"],
          when: "Found yesterday",
        },
      },
      {
        id: "trust",
        title: "It knows which document to trust",
        body: "When five documents describe the same thing, Plumb works out which one is the main document, the source of truth, and marks the others as working notes, older or replaced. You can overrule it, and it remembers.",
        note: "Ordinary documents carry no badge. Only the exceptions are marked.",
        // Shown as three DocumentRows.
        rows: [
          { title: "CAN architecture", path: "docs/architecture/can.md", kind: "Reference", badge: "Source of truth", health: "Up to date", age: "3 weeks ago" },
          { title: "CAN notes from the spring rewrite", path: "notes/can-rewrite.md", kind: "Working notes", badge: "Working notes", health: "May be out of date", age: "5 months ago" },
          { title: "CAN architecture (old)", path: "docs/old/can-v1.md", kind: "Reference", badge: "Superseded", health: "Kept as a record", age: "last year" },
        ],
      },
      {
        id: "remembers",
        title: "It remembers what you decided, and why",
        body: "Plumb keeps track of decisions and of the ideas you turned down, with the reasons. When someone, or some AI tool, proposes the same idea again, the reason is already there.",
        note: "Plumb shows the reason. It never blocks anyone.",
        // Shown as a KnowledgeCard (category Decision).
        card: {
          category: "Decision",
          health: "Up to date",
          title: "Poll the trim sensor instead of subscribing",
          summary: "Chosen in March because the hardware could not be shown to support subscriptions. Revisit when a capture proves it can.",
          meta: "Decided 14 March · 2 alternatives recorded",
        },
      },
    ],
  },
  certainty: {
    title: "It never guesses out loud.",
    body: "Plumb draws what it knows and what it only suspects differently, so you can tell them apart at a glance.",
    rows: [
      { stroke: "solid", label: "Solid line: checked", body: "Plumb read it directly in your files. It is not a guess." },
      { stroke: "dotted", label: "Dotted line: worked out", body: "Plumb followed a stated rule to get here, and shows you the rule." },
      { stroke: "dashed", label: "Dashed line: suggested", body: "A model on your Mac thinks this may be true. It is always labelled, and it never counts as a fact." },
    ],
    note: "Plumb works fully without AI. Turn it on for summaries and suggestions. Turn it off and every check still runs.",
  },
  agents: {
    title: "Your AI tools read the right document first.",
    body: "AI coding tools believe whatever they read. Plumb gives them the main document for the job, tells them what is known to be wrong, and shows them what you already decided. They start from what's true.",
    points: [
      "It hands over the main document, not all forty.",
      "It says which documents are out of date before they are trusted.",
      "It brings up your earlier decision when an old idea comes back.",
      "AI tools can't change what counts as true. Only a person at the Mac can.",
    ],
    note: "Works with Claude Code and other tools that use MCP, and from the command line.",
  },
  privacy: {
    // The one deep navy band on the page.
    title: "Your code stays on your Mac.",
    body: "Plumb does its work on your computer. It doesn't upload your code or your documents, it doesn't track what you do, and it works without an account.",
    points: ["Nothing is uploaded.", "Nothing is tracked.", "No account is needed to use the app.", "Plumb never changes your files on its own."],
    link: { label: "Read the privacy promise", href: "/privacy" },
  },
  audience: {
    title: "Made for everyone on the project.",
    body: "Plumb asks once how you'll use it, then speaks your language. You can switch at any time, and nothing is hidden either way.",
    switchLabel: "Show the example as",
    options: [
      { id: "plain", label: "I'm not technical" },
      { id: "developer", label: "I'm a developer" },
    ],
    // The same Today list in the two registers. "plain" is shown first and is the default.
    sample: {
      plain: {
        headline: "2 things in this project may be out of date.",
        rows: [
          { title: "SETUP.md points to a file that was deleted on 4 March", meta: "Fix soon · in the version everyone shares" },
          { title: "An AI assistant says the trim guide is still correct", meta: "Just noting · in the copy you're working in" },
        ],
      },
      developer: {
        headline: "2 findings need you in this repository.",
        rows: [
          { title: "SETUP.md links to a file deleted in 4c19e02", meta: "Fix soon · branch main" },
          { title: "Agent says docs/trim-sensor.md still holds", meta: "Just noting · worktree ~/code/telltale-trim" },
        ],
      },
    },
    note: "The same facts, in different words.",
  },
  closing: {
    title: "Be one of the first to use Plumb.",
    body: "Plumb is being built now. Leave your email address and we'll write once, when it's ready for you to try.",
    primary: { label: "Get early access", href: "/early-access" },
    note: "Needs a Mac with macOS 26 or later.",
  },
} as const;
