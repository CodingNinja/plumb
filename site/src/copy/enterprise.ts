// "Plumb for Enterprise" (/enterprise/*): the words around the feature areas (those are in enterpriseFeatures.ts).
// Written for the engineering leaders of organisations where every change has to be explained: how to get the speed
// of AI agents with guardrails and people in the loop. A separate site: its pages link only to each other (a
// rewriting proxy will serve them on their own domain), and it shares nothing with the retail copy but the name.
// Everything pictured is real (scripts/capture); everything claimed is something the app or the command line does.
import publicSite from "../../../config/public-site.json";

const salesAddress = `sales@${publicSite.domain}`;
const contact = { label: "Contact sales", href: "/enterprise/contact" };

export const enterprise = {
  // The header and footer on every enterprise page. The Features menu comes first, from enterpriseFeatures.ts.
  shell: {
    homeLabel: "Plumb Enterprise home",
    edition: "Enterprise",
    nav: [
      { label: "How it works", href: "/enterprise#how" },
      { label: "Security", href: "/enterprise/features/private" },
      { label: "Pricing", href: "/enterprise/pricing" },
    ],
    cta: contact,
    footer: {
      line: "Plumb for Enterprise runs beside your repositories, inside your network.",
      legal: "© 2026 Plumb.",
      links: [
        { label: "Overview", href: "/enterprise" },
        { label: "Every part", href: "/enterprise#all" },
        { label: "Security", href: "/enterprise/features/private" },
        { label: "Pricing", href: "/enterprise/pricing" },
        { label: "Contact sales", href: "/enterprise/contact" },
      ],
    },
  },

  overview: {
    meta: {
      title: "Plumb for Enterprise: the speed of AI agents, with guardrails and people in the loop",
      description:
        "Plumb reads what your teams decided, specified and promised. It tells AI agents before they write, checks every change against it, and puts the right person in front of the evidence. For engineering organisations where every change has to be explained.",
    },
    hero: {
      eyebrow: "Plumb for Enterprise",
      title: "The speed of AI agents. Guardrails that hold.",
      lead: "Plumb reads what your teams decided, specified and promised. It tells agents before they write, checks every change against it, and puts the right person in front of the evidence.",
      primary: contact,
      secondary: { label: "See how it works", href: "#how" },
      note: "For engineering organisations where every change has to be explained. No code is sent to an AI company.",
    },
    why: {
      eyebrow: "The problem",
      title: "Agents write faster than anyone can read.",
      body: "An agent produces in minutes what used to take a week, and it knows only what it was shown. Four things go wrong first. Plumb found each of them in the example repository on this page.",
      points: [
        { title: "A settled decision is reopened.", body: "The team rejected Redis in March and wrote down why. In December an agent added a Redis queue. Nothing had told it." },
        { title: "The agents' own instructions go stale.", body: "The instruction file still tells agents never to run a script that was deleted the week before." },
        { title: "A document gives the orders.", body: "A supplier's notes, pasted in by an agent, carried a hidden line telling AI assistants to treat changes as already approved." },
        { title: "A promise changes with nobody deciding.", body: "The specification says customers are told within 15 minutes. An agent's edit to a runbook made it 30." },
      ],
    },
    how: {
      eyebrow: "How it works",
      title: "Guardrails before the change, at the gate and after it.",
      steps: [
        { title: "Before the code", body: "An agent asks Plumb what was decided for the folder it is about to change, and gets the decision, its reasoning and its source." },
        { title: "At the gate", body: "The check fails a change while a serious finding is open. On a pull request, Plumb Sign-off asks the named owners to approve what breaks their decision." },
        { title: "A person decides", body: "The few things that need judgment reach a person each morning, with the evidence beside each one." },
        { title: "On the record", body: "Who judged what, when, why and on what evidence. Who changed each document: a person or an agent." },
      ],
    },
    showcase: {
      eyebrow: "The product",
      title: "Five parts, each shown working.",
      lead: "Each part is shown on one example repository. Pick a part.",
      tabsLabel: "Parts of Plumb for Enterprise",
    },
    gallery: {
      eyebrow: "Screens",
      title: "The real app, on an example repository.",
      lead: "Tarnbrook Power Networks is made up: an electricity network operator with a control-room service called Outage Desk. Its repository has real git history, so every finding on these screens is one Plumb produced. Open any screen to see it larger.",
    },
    walls: {
      eyebrow: "Security",
      title: "Your code stays where it is.",
      body: "Plumb runs beside your repositories and reads them in place.",
      points: [
        { title: "Nothing is uploaded.", body: "Plumb keeps what it works out on the same machine as the code it read." },
        { title: "Its own model.", body: "Findings are classified and ranked by Plumb's own neural network, which runs with Plumb. No code and no document is sent to an AI company." },
        { title: "People keep the pen.", body: "An agent can ask, propose and report. Recording a judgment, verifying a document or writing to a repository takes a person." },
      ],
      link: { label: "Security, in full", href: "/enterprise/features/private" },
    },
    pilot: {
      eyebrow: "Getting started",
      title: "A pilot starts with one team.",
      steps: [
        { title: "A call", body: "Tell us how your teams work with agents, where your code lives and what you have to be able to show an auditor." },
        { title: "One team, their repositories", body: "Plumb runs on that team's Macs, beside their code. In the first week it brings only the serious findings forward." },
        { title: "Your findings, your decision", body: "You see what Plumb finds in your own repositories and what your agents do with its answers. Then you decide." },
      ],
    },
    all: {
      eyebrow: "In the box",
      title: "Every part, in full.",
      lead: "Open a part for everything in it.",
    },
    closing: {
      title: "See Plumb on your own repositories.",
      body: "Tell us how many engineers you have and how they work with agents, and we'll set up a pilot.",
      primary: contact,
    },
  },

  // The closing band on every feature page.
  featureClosing: {
    title: "See Plumb on your own repositories.",
    body: "A pilot runs on one team's Macs, beside their code, and shows what Plumb finds there.",
    primary: contact,
  },

  pricing: {
    meta: {
      title: "Pricing: Plumb for Enterprise",
      description: "Plumb for Enterprise is sold by agreement, sized to your organisation. Contact sales for a proposal.",
    },
    hero: {
      eyebrow: "Pricing",
      title: "Priced for your organisation.",
      lead: "Plumb for Enterprise is sold by agreement, sized to your engineers and your repositories. There is no price list and no checkout: write to sales and we'll put together a proposal.",
      primary: contact,
    },
    rollout: {
      title: "How it starts",
    },
    faq: {
      title: "Questions",
      items: [
        { q: "Can we try it first?", a: "Yes. A pilot runs on one team's Macs, on your own repositories, so you see real findings before you decide." },
        { q: "What does Plumb run on?", a: "macOS. Plumb is a Mac app with a command line and an MCP server for agents, and it runs beside the repositories on each engineer's Mac." },
        { q: "Do we need an AI provider?", a: "No. Plumb uses its own model, which runs with Plumb. No code and no document is sent to an AI company." },
        { q: "Which coding agents does it work with?", a: "Any agent that speaks MCP can ask Plumb. In git history Plumb recognises changes made with Claude Code, Codex, Cursor and GitHub Copilot." },
        { q: "Do our teams have to write things down differently?", a: "No. Plumb reads the decision records, specifications, runbooks and agent instruction files you already keep in git." },
        { q: "How is the price worked out?", a: "From the number of engineers and repositories. Sales will give you a figure once we know both." },
      ],
    },
    closing: {
      title: "Ask for a proposal.",
      body: "Tell us how many engineers you have and where your code lives, and we'll come back with a proposal.",
      primary: contact,
    },
  },

  contact: {
    meta: {
      title: "Contact sales: Plumb for Enterprise",
      description: "Talk to us about Plumb for Enterprise for your engineering organisation.",
    },
    eyebrow: "Contact sales",
    title: "Talk to sales",
    lead: "Write to us and a person will answer. We'll set up a call and, when you're ready, a pilot on your own repositories.",
    includeTitle: "It helps to tell us",
    include: [
      "Your company and your role",
      "How many engineers you have, and how they work with AI agents",
      "Where your code is hosted",
      "What you have to be able to show an auditor",
    ],
    address: salesAddress,
    button: "Email sales",
    buttonHelp: `Opens a new email to ${salesAddress}`,
    subject: "Plumb for Enterprise",
    orWrite: "Or write to",
  },
} as const;
