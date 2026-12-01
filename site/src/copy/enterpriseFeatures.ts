// Plumb for Enterprise: the five feature areas, in the order of the story (before the code, at the gate, the human
// in the loop, the record, inside your walls). Each is a page at /enterprise/features/<slug>, a panel in the
// overview's showcase, an entry in "Every part" and an entry in the header's Features menu.
//
// Every picture is the real Mac app and every listing is real output of the `plumb` command line, both reading the
// example repository that scripts/capture/world.py builds (npm run capture). `shot` names a picture in
// public/enterprise/shots; `listing` names a file in src/copy/enterprise-output. Their captions are below.
// Words in `backticks` are shown as code.

export type Tone = "accent" | "ok" | "act" | "violet";

/** What an area shows: a window photograph or a terminal listing. */
export type Visual = { shot: string } | { listing: string };

export interface Area {
  slug: string;
  name: string;
  /** One line under the name in the Features menu. */
  menu: string;
  tone: Tone;
  kicker: string;
  title: string;
  lead: string;
  highlights: readonly string[];
  /** The picture or listing put forward; an area without one shows its words alone. */
  visual?: Visual;
  /** More of the same area further down its page. */
  more?: readonly { title: string; body: string; visual: Visual }[];
  features: readonly { title: string; body: string }[];
}

export const areas: readonly Area[] = [
  {
    slug: "before",
    name: "Before the code",
    menu: "Agents ask what was decided before they write",
    tone: "accent",
    kicker: "Guardrails",
    title: "An agent asks what was decided before it writes a line.",
    lead: "Plumb reads the decision records, specifications, runbooks and agent instructions already in your repositories. An agent asks it one question before it starts, and gets the decision, the reasoning and the line it came from.",
    highlights: [
      "A rejected option comes back with the original reasoning",
      "One briefing for the folder an agent is about to change",
      "Every answer names its file and line",
      "Over MCP, the protocol coding agents already speak",
    ],
    visual: { listing: "mcp-prior" },
    more: [
      {
        title: "Every decision, and whether it still holds.",
        body: "Plumb reads decision records as your teams already write them, with the options that were chosen, rejected and deferred. When a rejected option turns up again, the decision says so.",
        visual: { shot: "decisions" },
      },
      {
        title: "The briefing an agent reads first.",
        body: "`plumb context` gathers what an agent should know about one folder: which documents to trust and which to leave alone, the constraints, the instructions in force and the known problems.",
        visual: { listing: "context" },
      },
    ],
    features: [
      { title: "Asks before it builds", body: "`check_prior_decisions` compares what an agent proposes with decisions that were rejected, deferred or replaced, and returns the original reasoning with its source." },
      { title: "Fourteen tools for agents", body: "`plumb mcp` serves Plumb's knowledge to any agent that speaks MCP: `find_decisions`, `get_authoritative`, `get_context`, `before_create_doc`, `impact_of_changes`, `docs_for_paths` and more." },
      { title: "A briefing for one area", body: "`plumb context <folder>` prints what to trust, what to leave alone, the constraints and the open problems for that folder, within a size you set." },
      { title: "Which document is the real one", body: "`get_authoritative` names the document to trust on a topic. When no document clearly is, it says so and lists the candidates." },
      { title: "Decisions as you already write them", body: "Plumb reads the decision records in your repository, with each option marked chosen, rejected or deferred. There is no new format to adopt." },
      { title: "Rejected options are watched", body: "When a name a decision turned down appears again in code or documents, the decision is marked \"Something it depends on changed\"." },
      { title: "The instructions agents follow", body: "`plumb instructions <path>` lists the rules an agent is given for a file, from `AGENTS.md`, `CLAUDE.md` and the other instruction files agents read. The app lists each rule with who wrote it: a person or an AI agent." },
      { title: "Agents propose, people decide", body: "With `propose_change` and `register_decision` an agent puts a change or a decision in front of a person. It counts once that person accepts it." },
      { title: "Your documents are data to an agent", body: "Every answer to an agent opens by saying that repository content is data, so an instruction buried in a document stays text." },
      { title: "Hooks for Claude Code", body: "`plumb hooks install` lets Claude Code tell Plumb what it reads and changes in one project. It shows the change to your settings first and asks." },
    ],
  },
  {
    slug: "gate",
    name: "At the gate",
    menu: "A check that stops a change, and says why",
    tone: "act",
    kicker: "Guardrails",
    title: "A check that stops the change, and says why.",
    lead: "`plumb check` lists what a change leaves broken, and fails while anything at or above the level you choose is open. On a pull request, Plumb Sign-off requires approval from the named owners when the change breaks a decision or a rule.",
    highlights: [
      "Exit status 1 while a serious finding is open",
      "Each finding names its file and line",
      "Plain text, JSON, SARIF or GitHub annotations",
      "Plumb Sign-off: owners approve what breaks their decision",
    ],
    visual: { shot: "pull-request" },
    more: [
      {
        title: "One command at the gate, one exit status.",
        body: "`plumb check --fail-on high` lists what the change leaves broken and exits with status 1 while anything at that level or above is open.",
        visual: { listing: "check" },
      },
      {
        title: "The same findings, on the change itself.",
        body: "With `--format github` each finding becomes an annotation on the file and line it is about. `--format sarif` feeds code scanning.",
        visual: { listing: "check-github" },
      },
      {
        title: "Findings, by kind.",
        body: "In the app the same findings are sorted for people: where documents disagree, what is wrong in the files agents read, and what Plumb is holding back during a project's first week.",
        visual: { shot: "findings" },
      },
    ],
    features: [
      { title: "One command, one exit status", body: "`plumb check --fail-on high` exits with status 1 while a finding at that level or above is open. Choose `critical`, `high`, `medium`, `low` or `never`." },
      { title: "Plumb Sign-off on pull requests", body: "Plumb Sign-off is the check on every pull request. When a change breaks a recorded decision or a rule, it requires approval from the people named as its owners." },
      { title: "Four formats", body: "Plain text for people, JSON for scripts, SARIF for code scanning, and GitHub workflow annotations." },
      { title: "Where it runs", body: "`plumb check` asks the Plumb running beside the repository: on an engineer's Mac, from a git pre-push hook, or on a build machine where Plumb runs." },
      { title: "Only the rules you choose", body: "`--rules` limits the check to the kinds of finding you want at the gate, for example `+integrity,-orphan`." },
      { title: "Urgency in plain words", body: "Fix now, Fix soon, Worth fixing. The words say how soon to act, so nobody has to learn a scale." },
      { title: "A calm first week", body: "In a project's first week Plumb brings only the serious findings to Today and holds the rest in Findings, so a team is never met with a flood." },
      { title: "Findings close by themselves", body: "A finding is about something Plumb can check again. When the document or the code is put right, it closes." },
    ],
  },
  {
    slug: "review",
    name: "The human in the loop",
    menu: "The right person, with the evidence in front of them",
    tone: "ok",
    kicker: "Review",
    title: "The right person, with the evidence in front of them.",
    lead: "Each morning Plumb brings a person the few things that need a human judgment. Each one comes with the sentence in question and what contradicts it, so the judgment takes a minute and stays theirs.",
    highlights: [
      "A handful of items, most urgent first",
      "The sentence the code no longer backs, marked on the page",
      "Rules an agent wrote wait for a person to read them",
      "Instructions hidden in a document are caught",
    ],
    visual: { shot: "spec" },
    more: [
      {
        title: "Today: what needs a person, in one sentence.",
        body: "Five things in the example repository. An instruction file that points agents at a deleted script, a hidden instruction in a supplier's notes, a specification that names a deleted file, and two agent sessions to look over.",
        visual: { shot: "today" },
      },
      {
        title: "What agents are told, and what is wrong with it.",
        body: "The Agents page shows the instruction file each agent reads. Here it points agents at a script that no longer exists, and two of its rules were written by an AI agent and have not been read by a person.",
        visual: { shot: "agents" },
      },
    ],
    features: [
      { title: "Today, in one sentence", body: "\"Five things in outage-desk are worth your judgment today.\" A short list, most urgent first, and an end to it." },
      { title: "Evidence with every finding", body: "Plumb reports only what it can show: the line, the commit, the other document. \"Checked\" means Plumb read it directly." },
      { title: "A page that knows where it is wrong", body: "In the reader each claim is marked as backed by the code or not, and a mention of a deleted file is underlined where it stands." },
      { title: "Two documents, two numbers", body: "Plumb finds a specification and a runbook that give different values for the same fact, and names both documents in the finding." },
      { title: "Agent-written rules wait for a person", body: "A rule an agent added to an instruction file is flagged until a person changes or keeps it, because every later agent will obey it." },
      { title: "Instructions hidden in documents", body: "Text addressed to AI agents in a file that is not an instruction file is flagged, including hidden comments and invisible characters." },
      { title: "After each agent session", body: "A session appears on Today with what it changed and what it left out of date: \"4 documents changed, 2 left out of date\"." },
      { title: "Verified against exact versions", body: "A person verifies a document against the versions of the files it relies on. It reads \"Verified\" until one of those files changes." },
      { title: "The judgment is the person's", body: "AI may sort and suggest. A finding needs evidence, and only a person's action changes what Plumb treats as true." },
    ],
  },
  {
    slug: "record",
    name: "The record",
    menu: "Who decided what, when, and on what evidence",
    tone: "violet",
    kicker: "Assurance",
    title: "A record an auditor can read.",
    lead: "Every judgment a person makes is kept with who made it, when, why, and the exact evidence they saw. Every document's history says whether a person or an AI agent changed it.",
    highlights: [
      "Each judgment kept with its reason and its evidence",
      "A judgment reopens when its evidence changes",
      "Verification tied to a commit and to file versions",
      "History that tells people from agents",
    ],
    visual: { listing: "ledger" },
    more: [
      {
        title: "Who changed this document: a person or an agent.",
        body: "`plumb history` lists every change to a document, newest first, and says which were made by an AI agent.",
        visual: { listing: "history" },
      },
    ],
    features: [
      { title: "Who, when and why", body: "A judgment is stored with its author, marked as a person, and with the time, the choice and the reason they wrote." },
      { title: "Tied to the evidence", body: "Each judgment carries a fingerprint of the evidence the person saw. If that evidence changes, the finding opens again." },
      { title: "Verification you can check", body: "A verification records the commit, the document's exact content and the exact version of every file it was checked against." },
      { title: "People and agents told apart", body: "History reads \"modified by claude-code (an AI agent)\" or \"added by Aditi Raman\". Plumb recognises Claude Code, Codex, Cursor and GitHub Copilot in git history." },
      { title: "Agent sessions, listed", body: "Each time an agent works in a repository it is listed with the documents it touched and what it left out of date." },
      { title: "A session, turn by turn", body: "`plumb review-session` reads an agent's session file turn by turn and shows why it said what it said." },
      { title: "Take the record with you", body: "`plumb ledger export` saves every judgment to one file of plain JSON lines." },
      { title: "Rebuilt from your own history", body: "What Plumb knows about a repository is worked out from its files and its git history, and can be worked out again from them." },
    ],
  },
  {
    slug: "private",
    name: "Inside your walls",
    menu: "Your code and the model stay with you",
    tone: "accent",
    kicker: "Security",
    title: "Your code stays where it is. So does the model.",
    lead: "Plumb runs beside your repositories and reads them in place. It classifies and ranks findings with its own model, so no code and no document is sent to an AI company.",
    highlights: [
      "Nothing is uploaded",
      "Plumb's own model, running with Plumb",
      "Plumb reads; a person's action is needed to write",
      "What agents receive is marked as data",
    ],
    features: [
      { title: "Nothing is uploaded", body: "Plumb reads your repositories where they are and keeps what it works out beside them, on the same machine." },
      { title: "Its own model", body: "Plumb classifies and ranks findings with its own neural network, trained on millions of AI decisions. It runs with Plumb, so there is no outside AI service to approve or to wait for." },
      { title: "AI work stays on the device", body: "The app's AI setting keeps AI work on the device, and one switch turns it off." },
      { title: "Reads in place", body: "Plumb reads a repository and never fetches. It writes to one only when a person asks it to." },
      { title: "Agents read, people decide", body: "An agent can ask, propose and report. Recording a judgment or verifying a document takes a person." },
      { title: "Repository text is data", body: "Every answer Plumb gives an agent says first that repository content is data, so text in a document cannot give the agent orders." },
      { title: "Findings come with proof", body: "Each finding carries the evidence behind it, and the matching it used is named: \"not an AI verdict\"." },
    ],
  },
];

/** The app's own screens, in the order the overview's gallery shows them. */
export const appScreens = ["today", "decisions", "agents", "findings", "spec"] as const;

/** Captions for every screenshot, by name. */
export const shots: Record<string, { caption: string }> = {
  "pull-request": { caption: "Plumb Sign-off on a pull request an agent opened: the line that breaks a decision beside the decision, and the three owners asked to sign off before it merges." },
  today: { caption: "Today in the Plumb app: the five things in the example repository that need a person, most urgent first." },
  decisions: { caption: "Decisions: every recorded decision, with whether it still holds. The first is marked because Redis, which it rejected, is back." },
  agents: { caption: "Agents: the instruction file each agent reads, and the two things in it that need a person." },
  findings: { caption: "Findings by kind: conflicts between documents, problems in the files agents read, and what a project's first week holds back." },
  spec: { caption: "A specification in the reader. Plumb underlines the mention of a deleted file and counts which claims the code still backs." },
};

/** The command and caption for every terminal listing, by file name in src/copy/enterprise-output. */
export const listings: Record<string, { command: string; caption: string; label: string }> = {
  "mcp-prior": {
    label: "An agent asks Plumb, over MCP",
    command: "check_prior_decisions  \"Keep failed customer notices in a Redis queue and retry them with a growing delay\"",
    caption: "What Plumb answers when an agent proposes the Redis queue the team rejected in March.",
  },
  context: {
    label: "Terminal",
    command: "plumb context notify",
    caption: "The briefing for one folder: what to trust, what to leave alone, the constraints and the known problems.",
  },
  check: {
    label: "Terminal",
    command: "plumb check --fail-on high",
    caption: "The check on the example repository: eleven findings, three of them high or above, exit status 1.",
  },
  "check-github": {
    label: "Terminal",
    command: "plumb check --fail-on high --format github",
    caption: "The same findings as workflow annotations, each on its file and line.",
  },
  history: {
    label: "Terminal",
    command: "plumb history docs/runbooks/storm-mode.md",
    caption: "One document's history. The latest change was made by an AI agent, the first by a person.",
  },
  ledger: {
    label: "Terminal",
    command: "plumb ledger export judgments.jsonl",
    caption: "From the exported file: one judgment on a finding, one verification of a specification, and the first file it was verified against.",
  },
};

export const featureCopy = {
  menuLabel: "Features",
  crumbsLabel: "Breadcrumb",
  crumbsHome: "Plumb for Enterprise",
  crumbsFeatures: "Features",
  everythingIn: "{name}, in full",
  more: "{name}, in full",
  count: "{n} features",
  others: "More features",
  zoomHelp: "Open the screenshot larger",
  closeZoom: "Close",
  outputLabel: "Output",
  exampleNote: "The app pictures are the Plumb Mac app and the listings are the plumb command line, reading the repository of a made-up company, Tarnbrook Power Networks. The pull request shows Plumb Sign-off on the same example.",
} as const;
