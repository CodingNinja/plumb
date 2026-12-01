# pp-19: plain names, the final pass (2026-11-27)

Follows pp-07, pp-17 and pp-18. Reader profile: no developer name (Findings, Systems, Timeline, Agent Context, "AI agent",
"Copy Fix") in the places below. Developer profile: its names stay, and "AI agent" is its one word for AI (never "coding agent").

## One vocabulary for AI
- Reader: "AI assistant" (and "AI assistants"). Developer: "AI agent". Both were mixed in one profile; every string in scope now has
  exactly one pair. New reader twins use `<area>.plain.<name>` keys (PlumbRender: `wording.<name>` and `wording.<name>.plain`
  in ReaderInspector.xcstrings, one pair per phrase, chosen by `ReaderWording`).
- PlumbDesign cannot import PlumbShell, so `DSWording` (new, PlumbDesign) reads the same stored profile key as `ReaderWording`
  and only chooses between the two catalog strings. It carries no page names: those still come from the caller
  (`InspectorSectionKind.title(findingsPageName:)`) and, in the app, from `PageNames`. Reader names done this way: FindingCard
  actions and help, FindingDot spoken prefix ("Thing to check"), severity help, "AI assistant says", the AI-off empty state.
- PlumbRender: the reader's statement list ("Open Thing to Check", the copy button and its help), evidence card (copy button,
  copied notice, "Mark as refuted" note), inspector (loading, empty, "AI assistant says", actor "AI assistant"), hover peek
  ("3 things to check"), VoiceOver rotor (the findings rotor is named by `ReaderWording.findingsName`), the "Agent instructions"
  intent, the refute sheet sentence, "Finding changed" error (`error.finding_changed.plain`), the overlay kind name.
- Shell: Library ("Project area" group, "Not assigned to a project area", "AI assistant instructions" intent; the lens uses the
  Findings page's own `FindingsFilter.title(register:)`), Findings (category, basis, archive notes, help texts, fix-copied notice),
  Triage (all action tooltips, copied notice, "Only this one"), Settings (Agents & API pane is "<AI assistants> & API", built
  from `PageNames`; access, connections, notification alert sentence), RefusalReport (all 13 strings both ways).

## One copy command (lead decision: Copy acts on what is in front)
- Edit > "Copy for an AI Assistant" (reader) / "Copy for an AI Agent" (developer), ⇧⌘C. Registry id `edit.copyForAI`
  (replaces `edit.copyAgentContext` and `edit.copyFixPrompt`). Catalog `cmd.edit.copyForAI` with `.plain`, `.help(.plain)` and
  `.help.disabled(.plain)`; `CommandText.title(_:alternate:register:)` and `CommandText.help(_:enabled:register:)` pick them.
- It acts on, in this order: a page that offers a brief through `SystemCommandTarget` (renamed `canCopyForAI` /
  `performCopyForAI`: the System page's context capsule, a decision's or an idea's brief), then the focused finding or Today
  card's fix prompt (`TriageTarget`, action `.fixPrompt`). Nothing in front: disabled, and its help says what it copies and what
  to open ("Nothing to copy here. Open a project area, a thing to check, a decision or an idea ...").
- Its P key: P stays the focused card's own key for the same action (the card shows it as a keycap and the card hint says
  "P Copy for an AI Assistant"), so it is re-pointed rather than removed: the entry is `⇧⌘C` with alternate `P`, owner `m7a-09`
  in `alternateOwners`, listed once in the Keyboard Shortcuts window as "⇧⌘C P". The separate triage-group row "P" is gone.
- Every on-screen copy button uses `CommandText.copyForAI(register:)` (System page, its capsule sheet, decision and idea pages and
  their list menus, ItemView, Findings list/archive buttons and context menu, Triage action title) or its PlumbKit twin
  (FindingCard actions, evidence card, statements list: `ReaderWording.copyForAI`, `DSWording`). The PlumbKit pairs repeat
  the two strings because PlumbKit cannot import the Shell; a test must keep them equal to `CommandText.copyForAI` (owed).
- Not wired: a plain document (the reader window) has no whole-document brief to copy, so the item is disabled there; the
  statements list and evidence cards keep their own buttons with the same words. The Agents page's own copy button
  (`agents.action.copy`) still says "Copy for an AI Agent" in the reader profile (AgentContext/ is outside this task; Needs).

## Built-once text (item 4)
- Today: the card memo (`TodayCardMemo`) keys each card on the register, so action names, tooltips, spoken row text and intent
  words are rebuilt when the profile changes. The screen data was already rebuilt (the cache key holds `isDeveloper`).
- Receipts: `SessionReceiptGroup` reads `\.wordRegister` (the stale-read warning, the spoken header) instead of `currentRegister`.
- Systems page: `SystemsViewState.reword(_:)` rebuilds the card health lines and summaries when the register changes
  (`onChange(of: register)` in `SystemsScreen`).
- Not done: the File and Folder pages build their system cards once per load (`SystemCardLink.cards(for:)`, outside scope);
  the Findings list builds category headings when rows change.

## Deliberately kept (a reader may still see these developer names)
- Settings > General page-names picker "Technical terms (Findings)" and the developer card summary "Repositories, branches
  and findings": they describe the developer choice to a person choosing a profile (pp-18).
- The Markdown briefs copied for an AI tool ("System: x" and so on): pasted text, not shown on screen (pp-18).
- File names: `AGENTS.md`, `CLAUDE.md` and "Claude Code" are names of real files and tools.
- "System Settings", "Open System Settings", "System" appearance: they are macOS's own names.
- "Finding documents" (sidebar footer, a verb) is not the noun.
- Dev branches of every pair (the `.technical` strings) and `lens.build.term.findings` (the developer lens).
- Unused catalog entries (no code references them): `findings.action.copyFix.help`, `row.a11y.findings %lld %@`.
- Bare "Agent" in Today/Agents developer strings ("Agent session", "An agent proposed ..."): developer register, kept.

## Still showing a developer name to a reader (needs a grant or is out of scope)
- AgentContext/ (the "AI assistants" page): its body text and copy button; Palette/ `palette.kind.system` ("System", the VoiceOver
  word of one row); Window/Content/TodayDestination.swift; Core/ShellText; the mac catalog `Reader.xcstrings` (`evidence.changed` is
  now worded by PlumbRender's `ReaderWording.evidenceChanged`).

## Spec deltas
- design/APP_DESIGN section 4.8 lists "Copy Agent Context" and "Copy Fix Prompt": now one item, "Copy for an AI Assistant / Agent".
  Section 4.7: the triage-group P row is gone, ⇧⌘C shows "⇧⌘C P". APP_DESIGN is not edited here.
