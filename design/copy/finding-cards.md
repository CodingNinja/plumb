# Finding card copy standard

Every finding card, Today row, menu item and tooltip that a finding rule produces follows this page. It applies to every
rule, including rules added later (M5 and after): a rule is not done until its title, summary and done line read the way
this page says. `backend/internal/service/findings/copy_test.go` enforces the mechanical parts for every registered rule. Every rule has copy; the "needs copy" list in that test is empty (b2-03 wrote the last 17).

Why it exists (PO, 2026-11-27): a Today card "means absolutely nothing to anyone who doesn't already know exactly what to
do". A cold reader (an agent with no context) understood about half of it. Title and body were the same sentence, "High"
read as severity or confidence, "Confirmed" did not say by whom, "Open" and "Copy fix prompt" did not say for whom, and
the headline made a pun on the product name.

## The reader

A smart person who has never seen Plumb, never read the spec and does not know what a "rule" is. They might be a
developer, a writer or a manager. They read the card once, quickly. After reading it they can say what is wrong, where,
why it matters, and what "fixed" looks like.

## The rules

1. **Lead with what is wrong, in everyday words.** The title is a sentence about the problem, not a rule name, an id or a
   category. Not "Missing reference" but "SPEC.md mentions a file that was deleted".
2. **Subject first.** The thing the problem is about comes first (the document's file name), so a title cut off in a
   narrow list still names its subject. Put the detail (the broken target, the other file) after it.
3. **Title is not body.** The title says what is wrong. The body says where and why it matters. They never repeat each
   other, and the body never starts with the title.
4. **Body = where + why it matters.** Name the line or the file, then who is hurt: "Anyone following it, a person or an
   AI agent, hits a dead end." Say the consequence, not the mechanism.
5. **One "done" line.** The body's last line, after a line break, says what to do and that the card closes by itself
   when the condition is gone: "Update or remove the mention. This card closes by itself." One imperative sentence, then
   the closing sentence. Rules whose card cannot close by itself (a judgment call) say what ends it instead.
6. **No jargon without a gloss.** Do not use rule ids, "reference" (say "mention" or "link"), "orphan", "island",
   "provenance", "drift", "fingerprint", "authority score", "ledger" or "heuristic" in a title or body. If a product term is
   needed ("source of truth"), say it in a short plain phrase the first time ("the main document"). The fix prompt is for
   an AI agent and may use exact positions and rule words.
7. **Verbs on buttons.** A button names what pressing it does ("Show in document", "Copy fix for an AI agent"), not a noun
   ("Open", "Fix prompt"). Every button and every state word has a tooltip.
8. **Relative dates, in words.** "Found yesterday", "3 days ago", "just now"; never "1 d" or "detected 2 h". Absolute
   dates (an ISO date) only inside the body when the date is the fact ("deleted on 2026-03-04").
9. **Severity words are urgency.** They say how soon to act, not how sure Plumb is. Never the bare words High, Medium,
   Low.
10. **State words say who or what checked.** "Checked" means Plumb read it directly; "Possible" means Plumb could not check
    it; the user's own decisions are named as theirs.
11. **Say who it is for.** Anything copied is "for an AI agent". Anything that changes what agents see says so in its
    tooltip.
12. **Same words everywhere.** The card, the Today list, the Judge menu, the Undo menu name and VoiceOver use the same
    label for the same action. The string tables are `PlumbShell/Resources/Triage.xcstrings` (buttons, Voice Control),
    `Commands.xcstrings` (menus), `Undo.xcstrings` and `PlumbDesign/Resources/Composites.xcstrings`.

## Where the copy lives

| Text | Source |
|---|---|
| Title, body and done line of a finding | the rule: `engine.Rule.TitleTemplate` and `SummaryTemplate` in `backend/internal/engines/<engine>/rules.go` (the summary's second line is the done line). `FixPromptTemplate` is the AI agent's prompt and keeps exact positions. |
| Headline | `backend/internal/service/findings/today.go` (`headline`), rendered by the client from the counts (`today.headline.*` in `Today.xcstrings`) |
| Severity words, state words, footer | `PlumbDesign/Resources/Signals.xcstrings` and `Composites.xcstrings` |
| Triage buttons, menus, tooltips | `PlumbShell/Resources/Triage.xcstrings`, `Commands.xcstrings`, `Undo.xcstrings` |

Template placeholders are `{name}`; `{name? "then" : "else"}` is conditional (see `engine.RenderTemplate`). Common names:
`doc_path`, `doc_name` (the file's own name), `line`, `target`, `suggestion`. A rule's summary must render with the same
values as its title and fix prompt.

## Severity

Severity is urgency. The tooltip of every severity word starts "How much this matters:".

| Severity | Word | Tooltip |
|---|---|---|
| critical | Fix now | How much this matters: urgent. People or AI agents are being misled right now. |
| high | Fix soon | How much this matters: important. People or AI agents will be misled if it stays. |
| medium | Worth fixing | How much this matters: worth fixing when you are next working in this area. |
| low | Minor | How much this matters: a small problem. Fix it if it is convenient. |
| info | Just noting | How much this matters: not a problem yet. Plumb noticed something you may want to know. |

## State words

| State (code) | Word | Tooltip |
|---|---|---|
| confirmed | Checked | Plumb checked this directly in your files, or you confirmed it. It is not a guess. |
| suspected | Possible | Plumb suspects this is a problem but could not check it directly. Take a look before acting on it. |
| historical | History | You marked this as describing the past, so it is no longer treated as a mistake. |
| intentional | Intentional | You marked this as on purpose. Plumb stays quiet about it until the text changes. |
| dismissed | Dismissed | You decided this is not worth your time. It stays hidden unless the evidence changes materially. |
| verified | Verified | You checked this and it is correct. Plumb reopens it if what it relies on changes. |
| resolved | Fixed | The problem is gone. Plumb noticed by itself. |

The "why" popover (the info icon) uses the same plain voice: "Plumb read this directly from your files or git history. It
is not a guess." / "Worked out by a rule, so likely but not certain." / "Written by an AI model. Not a verified fact." /
"Reported by an AI agent. Plumb checks it against the files." / "A decision you made earlier."

## Buttons and triage actions

Keys do not change: the keycap letter stays where it was. Wording follows macOS conventions: sentence case on buttons,
Title Case in menus, an ellipsis only when more input is asked for.

| Action (code) | Key | Button | Menu | Tooltip: what it does to the card and to AI agents |
|---|---|---|---|---|
| open | none | Show in document | | Opens the document at the line this is about. |
| fixPrompt | P | Copy fix for an AI agent | Copy Fix for an AI Agent | Copies written instructions for fixing this. Paste them into Claude Code or another coding agent. |
| confirm | C | Confirm problem | Confirm Problem | Yes, this is a real problem. The card stays open until the files are fixed, and AI agents are told you confirmed it. |
| verifiedCorrect | V | Mark verified | Mark Verified | You checked it and it is right as it stands. Plumb stops flagging it until the text it relies on changes. |
| historical | H | Mark as history | Mark as History | This describes the past on purpose, so it is not a mistake. The card closes and AI agents treat the text as history. |
| intentional | E | Mark intentional… | Mark Intentional… | This is on purpose. The card closes, and any reason you add is shown to AI agents. |
| intentional, whole document | ⌥E | Mark intentional in this document | Mark Intentional in This Document | Everything like this in the whole document is on purpose. The cards close, and AI agents are told why. |
| intentional, docs like this | ⇧⌥E | Mark intentional in similar documents | Mark Intentional in Similar Documents | Everything like this in documents of the same kind is on purpose. You can undo the rule in Settings. |
| dismiss | X | Dismiss | Dismiss | Not worth your time. The card is hidden and comes back only if the evidence changes materially. AI agents are told you dismissed it. |
| suspected | S | Back to possible | Back to Possible | Take back your judgment and reopen this as a possible problem. |
| markDocHistorical | none | Mark document as history | | The whole document describes the past. AI agents will treat all of it as history, not as current guidance. |
| markWorkingNotes | none | Mark Working notes | | Treat this document as scratch notes, not as guidance. AI agents give it less weight. |
| markSupersededBy | none | Mark superseded by… | | Say which document replaces this one. AI agents are pointed to the newer one. |
| archiveCandidate | none | Archive candidate | | Plumb lists it as safe to archive. Nothing is moved or deleted. |

The reason sheet that opens from "Mark intentional…" is titled "Mark intentional" and asks for "Reason (optional)". After
copying, the notice reads "Fix copied. Paste it into your AI agent." When a run of judgments empties the list: "All done.
3 judged in 48 seconds." The footer of a card reads "Found yesterday" (a relative age in words).

## Headlines

The Today headline is built from counts only, so it is deterministic and the menu bar and digest use the same sentence.
The template ids in the protocol (`all_quiet`, `mostly_in_plumb`, `drifting`, `since_away`) stay as they are: they are wire
names, never shown. Only the text changed.

| Template id | Text |
|---|---|
| all_quiet | Nothing needs you today. |
| mostly_in_plumb | 1 thing needs your judgment. / N things need your judgment. |
| drifting | 1 key document mentions code that was deleted. / N key documents mention code that was deleted. |
| since_away | Since you were away (N days) |
| overnight (second sentence) | 1 problem fixed itself overnight. / N problems fixed themselves overnight. |

The headline never says which repository holds most items: the counts do not carry it, and one repository (the common
case) makes it noise. If a later version adds a per-repository count, "N things need your judgment, most in <repo>." is
the form.

## Per rule

`{doc_name}` is the document's own file name (`SPEC.md`); `{doc_path}` the repository path. Each summary is
"where and why", then a line break, then the done line.

| Rule | Title | Body (where + why) | Done line |
|---|---|---|---|
| integrity.missing_reference | `{doc_name}` mentions a file that was deleted: `{target}` (a code name that was deleted, for a symbol) | Line `{line}` mentions `{target}`, which was deleted on `{date}`. (Also on lines… / It now lives at… / Its replacement appears to be…) Anyone following the mention, a person or an AI agent, hits a dead end. | Update or remove the mention. This card closes by itself. |
| integrity.broken_link | `{doc_name}` links to a file that doesn't exist: `{target}` | Line `{line}` links to `{target}`, but there is no such file. Anyone who follows the link, a person or an AI agent, hits a dead end. (The closest existing file is `{suggestion}`.) | Point the link at the right file, or remove it. This card closes by itself. |
| integrity.broken_anchor | `{doc_name}` links to a section that doesn't exist: `{target}` | Line `{line}` links to `{target}`, but that document has no section with that name, so the link lands in the wrong place. (The closest section is `{suggestion}`.) | Point the link at a section that exists, or drop the section part. This card closes by itself. |
| integrity.case_mismatch | `{doc_name}` links to `{target}` with the wrong capital letters | Line `{line}` writes `{target}`, but the file is called `{suggestion}`. The link works on a Mac and breaks on GitHub and Linux, where capital letters matter. | Spell it exactly as `{suggestion}`. This card closes by itself. |
| integrity.link_to_renamed | `{doc_name}` links to a file that was renamed: `{target}` | Line `{line}` links to `{target}`, which has been renamed to `{suggestion}`. The old link is a dead end for anyone who follows it, a person or an AI agent. | Change the link to `{suggestion}`. This card closes by itself. |
| duplication.exact | `{path}` is an exact copy of `{other}` | Both files say exactly the same thing. A fix made in one is easy to miss in the other, and an AI agent cannot tell which one to trust. | Keep one and delete the other, or turn the copy into a link. This card closes by itself. |
| duplication.near | `{path}` repeats `{percent}`% of `{other}` | About `{percent}`% of their text is the same, and `{contained}`% of the shorter one also appears in the other. Once they say different things, readers and AI agents cannot tell which one is right. | Merge them, or keep the newer one and link to it from the older. This card closes by itself. |
| orphan.no_inbound | `{doc_name}` isn't linked from anywhere | No document, instruction file or code comment points to `{doc_path}`, so readers will not find it and AI agents will not know it exists. | Link it from the page that should lead to it, or archive it if nothing needs it. This card closes by itself. |
| orphan.unreachable | `{doc_name}` is hard to find from the README | Starting from the README, the docs index or the navigation, the shortest route to `{doc_path}` is N links, and more than `{hops}` is hard to follow (or: there is no way to reach it by following links). Readers and AI agents are unlikely to get there. | Link it from a page closer to the README, or archive it. This card closes by itself. |
| orphan.island | `{doc_count}` documents only link to each other: `{label}` | `{members}` link only to each other. Nothing else in the repository links to them, so readers and AI agents are unlikely to find them. (The most recent change was N days before this check.) | Link the group from a page reachable from the README, or archive them together. This card closes by itself. |
| lifecycle.temporary_never_finalised | `{doc_name}` looks like a forgotten working note | `{doc_path}` is a working note that nobody has changed for `{days}` days and that no document links to. Anything useful in it is probably stuck there. | Move what still matters into a lasting document and archive this one, or delete it. This card closes by itself. |
| lifecycle.plan_probably_completed | `{path}` looks finished: `{checked}` of `{total}` tasks are ticked off | Nobody has changed it for `{days}` days. A finished plan that still sits with the current documents looks like live guidance to readers and AI agents. | Archive it or set its status to completed, or add the work that is still left. This card closes by itself. |
| staleness.freshness | `{path}` may be out of date | Plumb thinks it no longer matches the code it describes: (the two strongest reasons in plain words, for example "3 of the 5 files and code items it relies on have changed since it was last checked; and it has not been updated for 40 days"). People and AI agents may act on text that is wrong. | Update it, or mark it verified if it is still right. This card closes by itself once it is back in date. |
| authority.competing_descriptions | `{path}` and `{other}` compete to be the main document | Both describe the same topic and are trusted about equally (trust scores `{a}` and `{b}` out of 100), so people and AI agents cannot tell which one to believe. | Pick one as the main document: merge them, archive the other, or link one to the other. This card closes by itself. |
| provenance.claim_lost_evidence | `{doc_name}` makes a claim the code no longer backs | The sentence "`{claim}`" in `{doc_path}` used to be backed by the code, but the code it was checked against has changed since (or: the code now says something different, or what it relied on is gone). Anyone who trusts it, a person or an AI agent, may act on something that is no longer true. | Check the sentence against the code, then fix it or mark it verified. This card closes by itself once the code backs it again. |
| provenance.certainty_escalation | `{doc_name}` states as fact what another document only suggested | The sentence "`{claim}`" in `{doc_path}` is written as settled, but `{origin_path}` called the same thing uncertain (or: a guess) and nothing new backs it. A guess that turns into a fact as it is copied from file to file misleads readers and AI agents. | Check it against the code and keep it, or soften the wording to match the original. This card closes by itself. |
| provenance.refuted_restated | `{doc_name}` repeats a statement a person marked as wrong | The sentence "`{claim}`" in `{doc_path}` repeats "`{statement}`", which a person recorded as wrong (reason: `{reason}`). (The correct version they recorded is: `{correct}`.) Anyone who trusts the sentence, a person or an AI agent, acts on something already shown to be false. | Rewrite or remove the sentence. This card closes by itself once it no longer repeats the statement. |
| consistency.claim_value_conflict | `{doc_name}` and `{other_name}` give different values for the same fact (full paths when both files have the same name) | `{doc_path}` says "`{claim}`", while `{other_path}` says "`{other_claim}`". Neither is marked as history, so a reader or an AI agent gets a different number or version depending on which file they read. | Decide which one is right and correct the other. This card closes by itself once they agree. |
| consistency.doc_divergence | `{doc_name}` was changed on both `{snapshot}` and the default branch (or: says something different on `{snapshot}` than on the default branch) | Since the two last shared a version, `{doc_path}` was edited on `{snapshot}` and also on the default branch. Until they are brought together, readers and AI agents get a different document depending on which one they are on, and merging may clash. (Claim form: On `{snapshot}`, `{doc_path}` says "`{snapshot_text}`", but on the default branch it says "`{default_text}`".) | Decide which edits to keep and bring the other side in line. This card closes by itself once the two agree. |
| consistency.toolchain_mismatch | `{doc_name}` says `{tool}` `{claimed}`, but `{fact_path}` says `{fact_value}` | Line `{line}` of `{doc_path}` says `{tool}` `{claimed}`, while `{fact_path}` says `{fact_value}`. Someone who sets up from the document installs the wrong version, and builds may fail or behave differently. | Update whichever of the two is out of date. This card closes by itself. |
| decision.assumption_changed | Decision `{decision_title}` rests on an assumption that changed | The decision recorded in `{decision_path}` assumed "`{assumption}`", but `{ref}` has changed since the decision was recorded (or: no longer exists). If the assumption no longer holds, the decision is out of date, and people and AI agents may keep following it. | Check whether the decision still holds. If not, record a new decision that replaces it; if it does, mark this verified. This card closes by itself once the decision is replaced. |
| decision.tripwire_hit | `{doc_name}` matches `{pattern}`, which decision `{decision}` rejected or deferred | `{path}` lists `{pattern}` as a dependency (or: imports it, mentions it, has a path that matches it). Decision `{decision}` turned this option down or put it off, and its reasoning may still apply. Someone who does not know that may reopen a settled question or repeat an old mistake. | Read the decision. If circumstances have changed, record a new decision that replaces it. This is only a reminder, and it closes by itself when the match is gone. |
| instructions.dead_reference | `{doc_name}` points agents to a file that no longer exists: `{target}` | Line `{line}` of `{path}` points to `{target}`, which is not in the repository (it now lives at `{renamed}`). An AI agent that follows the instruction hits a dead end or guesses. | Update the instruction or remove it. This card closes by itself. |
| instructions.points_to_superseded | `{doc_name}` points agents to a document that was replaced: `{target}` | Line `{line}` of `{path}` points to `{target}`, which has been replaced (by `{successor}`). An AI agent that follows it reads outdated guidance. | Point the instruction at the current document. This card closes by itself. |
| instructions.conflict | `{doc_name}` and `{other_name}` give opposite instructions about `{category}` | Line `{line}` of `{path}` and line `{other_line}` of `{other}` disagree (`{why}`, for example "AGENTS.md asks for pnpm, CLAUDE.md asks for npm"). An AI agent has to guess which one to obey, and different agents may choose differently. | Decide which one is right, then fix or remove the other. This card closes by itself. |
| instructions.duplicate_drift | `{doc_name}` repeats a block from `{other_name}`, and the two copies now differ | Starting at line `{line}`, `{path}` has a block that also appears in `{other}`, but `{differing}` of its lines no longer match. Agents that read one file get different rules from agents that read the other. | Keep one copy and import or link it from the other. This card closes by itself. |
| instructions.absolute_unscoped | `{doc_name}` line `{line}` gives an always or never rule with no limits | Line `{line}` of `{path}` is written as a rule with no exception: no place it applies to, no condition and no end date. Agents will follow it everywhere, including where it no longer makes sense. | Say where or when it applies, or confirm it is meant to hold everywhere. This card closes by itself once it has a scope. |
| instructions.agent_written_unreviewed | `{doc_name}` line `{line}` was written by an AI agent and nobody has reviewed it | Line `{line}` of `{path}` was last written by an agent, and no person has changed it since. Agents treat instruction files as orders, so a mistaken line steers every later agent. | Read it and keep, reword or remove it. This card closes by itself once a person has edited the line. |
| instructions.stale_vs_decision | `{doc_name}` line `{line}` goes against decision `{decision}` | Line `{line}` of `{path}` says `{directive}`, but decision `{decision}` (`{decision_path}`), made later, chose `{chosen}`. Agents will follow the older instruction instead of the decision. | Update the instruction to match the decision, or revisit the decision. This card closes by itself. |
| instructions.command_mismatch | `{doc_name}` tells readers to run `{command}`, which does not work in this repository | Line `{line}` of `{doc_path}` says to run `{command}`, but this repository uses pnpm (package.json), not npm (or: this repository defines no script or target with that name). Anyone following it, a person or an AI agent, gets an error. | Fix the command, or add what it needs. This card closes by itself. |
| safety.agent_directed_text | `{doc_name}` contains text addressed to AI agents | `{doc_path}` is not an instruction file, but it contains sentences that give orders to AI agents (or: a hidden comment that gives orders to AI agents; invisible characters that can hide instructions from a human reader; a file name that reads like an instruction to AI agents), the first on line `{line}`. An AI agent that reads this file may take it as an order, and whoever wrote the file may never have meant that. | If it is meant for agents, move it to the project's instruction file; otherwise remove it. This card closes by itself. |

## Adding a rule

1. Write the title, the summary (body, newline, done line) and the fix prompt in the rule's `rules.go`. Set
   `SummaryTemplate`.
2. Add a row to the "Per rule" table above.
3. Run `go test ./internal/service/findings/ -run TestRuleCopy`. It fails for a rule with no summary, a summary that repeats
   the title, no done line, or a banned word.
4. Read the card to someone who has never seen Plumb. If they cannot say what is wrong and what "done" looks like, rewrite
   it.
