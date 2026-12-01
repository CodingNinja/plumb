# pp-06: Ideas, redesigned (cards, article page, idea-to-system attribution)

Status: built (compiles: go build, go vet, swift build PlumbShell, xcodebuild Plumb; not tested, not rendered: token limit mode).
Spec: design/product-pages.md section 5, "Ideas, redesigned". Same patterns as decisions/pp-05-decisions.md.

## Backend
- **ideas.subsystem_key is now written.** The `ideas` engine (version 1 to 2) ends with an attribution pass
  (`attributeIdeas`) that runs on every run, even when no document changed (systems may have): the strongest member system of the
  idea's source document, else the system whose root holds that document's path (both through `sysgraph.Attribute`, the one shared
  rule), else the system holding the first three of its related code paths (extra `sysgraph.Decision` entries with only a Path; the
  first entry that places the key wins). An idea with none stays without a system; one whose system left the snapshot is cleared.
  New store call `DecisionTx.SetIdeaSystems` (same UPDATE-by-key as decisions, one feed row `ideas/repo:systems`). The engine now declares
  reads of subsystems.* and entity_members.* so it runs after the subsystems engine, and declares writing ideas.subsystem_key.
  Same overlay-snapshot caveat as decisions (ideas are shared across snapshots by content, systems are per snapshot). Not measured.
- No protocol change: `IdeaRow` already had everything the card and page need.

## Card (IdeaCard.swift; rows of the existing List, so selection, keys and menus stay native)
Title = the idea itself (`row.title`, else the first sentence of its summary). Under it one line of reasoning (callout, 2 lines
at most), then **Revisit when ...** (clock mark, bold label, the condition cut to its first sentence; tooltip and VoiceOver hint say
Plumb shows it but does not watch for it yet), then the status pill (status in words), the basis mark and the system.
Developer register adds the basis label and "TODO comment in code · path:line". All text is built once per data change (off the
main thread above 300 rows).
- Reasoning line: an idea that was set aside (deferred, rejected, abandoned) leads with why it was not taken, prefixed "Not now: " or
  "Not taken: " so a bare sentence is never ambiguous; any other idea leads with the reasoning, then the summary. Never repeats the title.
- Plain register says "Suggested" (proposed), "Done" (implemented), "Left alone" (abandoned); developer keeps the record's words.
  "Done" and "Open questions" match the lens names. Profiles only set the default words; every part stays on screen.
- No revisit condition: the line is left out of the card (not "none").

## Page (IdeaPage.swift)
Opening (status, basis, system, where it was found with the line, then Open Source, Show System, Copy for an AI Agent) > The idea
(large sentence, then the summary when it adds something) > Why it's interesting (quoted reasoning) > Why not now / Why not (quoted)
> Revisit when (quoted, then "Plumb doesn't watch for this yet.") > Related (Decision, System, Files, each linked) > the existing note.
- Heading is "Why not now" for a deferred idea and "Why not" for a rejected or abandoned one; "now" is untrue of a turned-down idea.
- Revisit when always appears for an idea that is not done: with the source's condition, or "The source does not say when to look at
  this again." Interesting / Why not / Related are omitted when the record has nothing for them.
- No date line: ideas never carry a date, so "date not recorded" would be noise on every page (a data gap, below).
- Shared code: `KnowledgeArticleSection` and `KnowledgeQuote` (KnowledgeParts.swift) are the article section and quote bar. The
  Decision page still has its own private `ArticleSection` (outside this task's scope): it can adopt the shared one.
- The extractor stores the condition without its verb ("the API stabilises"), so the label supplies "Revisit when"; a leading
  "Revisit when" or "When" in the stored text is dropped so it is never said twice.

## Lenses
All, Open questions, Deferred, Rejected, Done kept as pp-03 built them (unchanged).

## Data gaps
- No date on ideas (so no "Noticed in March").
- "Revisit when" is shown, never watched.
- Attribution of an idea whose source document and related files are in no system leaves it without a system (the card omits it).
- KnowledgeBrief.idea (outside scope) is unchanged and does not name the revisit-watching gap.
