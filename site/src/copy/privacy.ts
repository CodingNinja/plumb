// "The privacy promise" page words. Written by the lead; builders place them and do not rewrite them.
// The PO stands behind every sentence here: do not add, soften or extend a promise. Ask the lead instead.
export const privacy = {
  meta: {
    title: "The privacy promise",
    description: "Plumb reads your code and documents on your Mac. Nothing is uploaded, nothing is tracked, and the app works without an account.",
  },
  title: "The privacy promise",
  lead: "Plumb reads some of the most private things you have: your code and what you've written about it. So the rules are short.",
  updated: "Last changed on 28 November 2026.",
  sections: [
    {
      title: "The Mac app",
      items: [
        { title: "Your code and documents stay on your Mac.", body: "Plumb reads and checks them there. It doesn't upload them to us or to anyone else." },
        { title: "Nothing is tracked.", body: "The app doesn't report what you do, which files you open or what it finds." },
        { title: "No account is needed.", body: "Plumb for Mac works without signing in to anything." },
        { title: "AI runs on your Mac, and only if you turn it on.", body: "Summaries and suggestions come from the model built into your Mac. Your text isn't sent to an AI service." },
        { title: "Plumb doesn't change your files on its own.", body: "It never deletes, moves or rewrites a document. If you ask it to set something up in your project, it shows you the exact change first." },
        { title: "You can throw its index away.", body: "Everything in it is worked out from your files and their history. Delete it and Plumb rebuilds the same answers." },
      ],
    },
    {
      title: "This website",
      items: [
        { title: "No tracking.", body: "This site doesn't use advertising trackers, analytics scripts or tracking cookies." },
        { title: "Your email address, if you give it.", body: "If you ask for early access, we keep your address to write to you about Plumb, and for nothing else." },
        { title: "Accounts come later.", body: "Accounts on this website aren't open yet. When they open, this page will say exactly what an account stores." },
      ],
    },
  ],
} as const;
