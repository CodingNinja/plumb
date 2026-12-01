# b2-30: "Why did it say no?" (Refusal Report)

APP_DESIGN 4.5.11, ship-if-green #1. What was built and the choices a reader would not guess.

## The op: `refusals.analyse {repo_id, text, agent?, path?}`
- Area knowledge, `repo:read`, app visibility (not an MCP tool). Not human-only: it reads and writes nothing; the text is
  never stored (the spec's secret scan/redaction before storing is moot while nothing is stored).
- Deterministic and bounded, no AI, no embeddings. Two paths, both labelled by what they are:
  1. **Instructions** (`query.MatchDirectives`): the refusal is compared with the agent instruction rules of the default
     snapshot (`DirectiveReader`, filtered by `agent`, rules scoped to a folder that cannot contain `path` are left out).
     Three tiers, best first: `quote` (the rule's normalised wording occurs in the text, rule has at least 4 content
     words), `close_wording` (at least 60 % and at least 3 of the rule's content words, plural-folded), `same_subject`
     (every word of the rule's subject is in the text, rule is must / must-not / avoid). At most 5 matches, 2000 rules
     compared (`checked.truncated` says when the bound stopped it).
  2. **Premise** (existing `query.Analyse`, now `AnalyseStores` so the service layer can hand it its own handles): for a
     "doesn't fit your project" refusal, the claims that state the premise, owner-stated claims that say otherwise,
     existing refutations, and a proposed refutation.
- A refusal classified `policy` (safety limit) or `harness` (permission/tool error) is matched against nothing: the report
  says it doesn't come from the project and offers no workaround (spec). Other bases (directive, premise, session,
  unsourced) are all matched against the instructions, because a quoted rule is worth showing whatever the wording.
- `currency` of a source: `superseded` when the document's authority label is superseded, `contradicted` when an
  owner-stated claim says otherwise (claims) , `hedged` for hedged/speculative claims, `current` means only "nothing marks
  it out of date", `unknown` when the authority could not be read. The Mac copy says exactly that, never "true".
- `checked` (rules compared, instruction files, whether claims were searched, truncated) is returned so "No source found"
  is an honest answer that says what was looked at.
- Fixes are data, applied by the person: `correct_agent` (text to paste), `open_source` (path:line), `record_refutation`
  (prefill; the Mac sheet asks for the one-line reason `refutations.record` requires, then writes it).

## Where the spec was not followed (for PO approval)
- Not built: the spec's paraphrase tier (FTS BM25 + embeddings), "Inferred" (on-device model), root-cause taxonomy
  beyond currency, "ADR supersedes the directive" detection (no decision engine reads for it yet; the demo plants one),
  commit/blame detail ("written 2026-03-02 · commit 4be19c0"; the op returns `written_at` and `origin` when the index has
  them), "This refusal was correct" (stamps `last_confirmed_at`; no store for it), "Save report" and `refusal_reports`
  storage, "Copy patch", "Mark superseded". Spec says fixes are copy-only in v1 plus ledger annotations; this build gives
  copy, open, and the refutation record.
- Basis labels ("Directive-based" with `refusal.basis@1` and the ● rule / ◐ parsed markers) are shown as one plain
  sentence plus "Read by rules, not by AI." Rule ids are not user text (quality bar section 4).
- The sheet's primary action is Analyse on ⌘↩, not Return: the paste field is multi-line, so Return types a newline.
  "Done" is the cancel action (Esc).
- **Menu:** the spec says "the Plumb menu (⇧⌘R)"; the section 4.8 registry already puts `repository.whyDidItSayNo`
  (⇧⌘R) in the Repository menu. Kept there (it acts on the window's repository, like Reconcile Now ⌘R beside it). Owner
  flipped from m13 to m7a so it ships. In "All repositories" it is disabled (one repository is needed), shown not hidden.
- **Sheet, not a window:** one sheet over the main window keeps the repository, and the evidence links open in the reader
  window beside it. Services and a global shortcut would want a window of their own: see Not done.

## Undo
The refutation is undone with the sheet's own undo (⌘Z while the sheet is key, or the Undo button): the model registers on
the sheet's `UndoManager` and calls `judgments.undo`. It does not join the window's Today/Findings `JudgmentUndoController`
(that one consumes `TriageRecord`s from the triage controller; a refusal report has none).

## Demo
The demo backend runs the same matcher over the planted rules, so the spec example traces to CLAUDE.md:36 ("Never add
database migrations without asking.", agent-written) with the telltale repository's ADR 0012 shown as saying otherwise and
the source marked contradicted. A premise refusal is answered with the real premise extractor and two planted claims
(one asserted, one hedged). Demo shell transcripts did not change (re-recorded: no diff).
