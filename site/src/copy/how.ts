// "How it works" page words. Written by the lead; builders place them and do not rewrite them.
export const how = {
  meta: {
    title: "How Plumb works",
    description: "Point Plumb at a project folder. It reads the documents and the code, checks one against the other, and tells you what needs a person.",
  },
  title: "How Plumb works",
  lead: "Point it at a project folder. It reads, it checks, and it tells you what needs a person. Here is each step.",
  // A real sequence, so these are numbered.
  steps: [
    {
      title: "Choose a project folder",
      body: "Plumb works on project folders that use Git, the tool most software teams use to keep their history. Choose one and Plumb starts reading. It only reads. It doesn't move, rewrite or delete anything.",
    },
    {
      title: "Plumb reads the documents and the code",
      body: "It works out what each document is: a guide, a plan, a decision, a set of instructions for AI tools. Then it notes what each one says about the code: the files it mentions, the functions it names, the numbers it quotes.",
      note: "While it reads, it says so: “Checking 40 of 214 documents”. It never tells you nothing needs you before it has finished.",
    },
    {
      title: "Today shows what needs you",
      body: "One short list. Each card says what is wrong, where, why it matters and what fixed looks like, with the evidence one click away. Cards close by themselves when the problem is gone.",
    },
    {
      title: "You decide, and Plumb remembers",
      body: "Fix it in your editor, hand the fix to your AI tool, or tell Plumb it's fine: this document is history, or this difference is on purpose. Plumb remembers what you said and stays quiet until something changes.",
    },
    {
      title: "Your AI tools start from what's true",
      window: "What your AI tool is given first",
      body: "Connect Claude Code or another AI coding tool. Plumb hands it the main document first, says what is out of date, and reminds it of the decisions you already made.",
    },
  ],
  checks: {
    title: "What it looks for",
    items: [
      "Links that go nowhere.",
      "Mentions of files and functions that were deleted or renamed.",
      "Documents that say the same thing twice, or disagree with each other.",
      "Plans that were finished long ago and still look open.",
      "Instructions for AI tools that contradict each other.",
      "Ideas that were turned down and are being proposed again.",
    ],
  },
  not: {
    title: "Plumb stays out of your way",
    items: [
      { title: "Your editor stays your editor.", body: "Plumb opens the exact line in it, so you fix things where you already work." },
      { title: "Answers you can check.", body: "Every answer comes from your own files, with the lines it came from." },
      { title: "Your work stays on your Mac.", body: "Plumb checks everything on your computer. Nothing is uploaded." },
      { title: "Your documents stay as you wrote them.", body: "Plumb never deletes, moves or rewrites a document. Every change is yours to make." },
    ],
  },
  faq: {
    title: "Questions",
    items: [
      {
        q: "Do I need to be a developer?",
        a: "No. Plumb asks once how you'll use it and uses plain words if you're not technical. Product owners, designers, writers and managers can read a project's documents and see which ones can be trusted.",
      },
      {
        q: "Does it use AI?",
        a: "Every check runs without AI. If you turn AI on, a model that runs on your Mac adds summaries and suggestions. Suggestions are drawn with a dashed line and labelled, and they never count as facts.",
      },
      { q: "Does my code leave my Mac?", a: "No. Plumb reads and checks on your computer. Nothing is uploaded." },
      {
        q: "Will it change my files?",
        a: "Not on its own. Plumb reads. When something needs fixing, you fix it in your editor or pass the fix to your AI tool.",
      },
      { q: "What do I need?", a: "A Mac with macOS 26 or later, and a project folder that uses Git." },
      {
        q: "What happens if I delete Plumb's index?",
        a: "Plumb rebuilds it, with the same answers. Everything in it is worked out from your files and their history.",
      },
      {
        q: "When can I get it, and what will it cost?",
        a: "Plumb is being built now and the price isn't set yet. Ask for early access and we'll write when there is something to try.",
      },
    ],
  },
  closing: {
    title: "See it on your own project.",
    body: "Leave your email address and we'll write once, when Plumb is ready for you to try.",
    primary: { label: "Get early access", href: "/early-access" },
  },
} as const;
