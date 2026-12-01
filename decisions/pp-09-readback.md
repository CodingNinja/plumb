# pp-09: the palette reads your question back (knowledge.understand)

PO 2026-11-27: build the "First slice (v1, no AI)" of design/ideas.palette-understanding.md. One of Plumb's two signature
moments ("Ask why, get the reason", design/product-pages.md section 4).

## What was built
- **One Go parser op, `knowledge.understand`** (package `knowledgesearch`, files `understand*.go`; app-only visibility
  today, MCP exposure later is a visibility flip plus an `understood` member on `search`). Params: `query`,
  `plain_words`, `limit`, `repo_path`. Result: `tokens` (kind, value, label, words, start, end, settled), `leftover`,
  `operator` (list, find, why), `matched`, `of`, `breakdown`, `answer`, `no_reason_for`, `rows`, `partial`, plus an
  English `read_back` for agents. Additive protocol: new schemas `KnowledgeUnderstand*.json` and one method block in
  `openrpc.json` next to `knowledge.recordPick`. The generated Go, Swift and TS were regenerated.
- **Palette** (⌘K): recognised words become capsules in the field, one read-back line sits under it, the first row is
  the Answer, the rows below are what fits, documents that mention the leftover words follow.

## How a question is read (deterministic, no AI, no network)
- Words are lower-cased letter and digit runs. At each word the longest phrase wins, against (a) this repository's
  systems (title, key, last folder of each root, and any one title word no other system uses) and (b) a small fixed
  vocabulary: kinds (ideas, decisions or decided, findings or issues, docs), states (open, parked, accepted, rejected,
  dropped, implemented, replaced, reversed, out of date) and the opener "why".
- Order is free ("helm ideas", "ideas about helm"). Small words (about, the, for, did, we, ...) go with a recognised
  word next to them and are never leftover; elsewhere they stay as typed. Leftover words are the subject.
- A system's full title or key beats a vocabulary word of the same length; a folder or title-word alias loses to it
  (so a folder called `docs` never swallows "docs").
- **Understood** means a kind word, "why" with a subject, or "stale". A system or state alone is not read: "helm" and
  "open helm" stay plain text, so ⌘K keeps finding the Helm system and the command "Open ...". (Open question for the
  PO: is that the right line? It protects the most common use of ⌘K.)
- Fuzzy: the subject goes through the b2-33 name scanner (`scan`, the same fuzzy matcher, masks and typo pass) over an
  index of idea and decision titles, questions and statements. Title matches win; question or statement matches count
  only when they begin at word starts. Not a second matcher.

## Scale (millions of commits, thousands of ideas)
- The vocabulary is built once per snapshot view (`view.vocabulary`, `sync.Once`) from the lists the search view already
  reads (cap 5,000 per list; `partial` says when a list was cut). Phrase map, per-kind display order, buckets by
  system, state and system+state, and per-system tallies are precomputed. A question with no subject words is map
  lookups and a slice prefix: no list is scanned. With a subject, one name scan over idea and decision names (16 bytes
  of mask per name before any text) runs, the same cost class as b2-33's. Documents and findings counts come from the
  Systems list's snapshot table (`lists.CountsOf`), which that list already keeps per snapshot generation.
- **Latency: not measured.**

## Palette behaviour
- Capsules form only for **settled** words (a space or punctuation follows), so a word still being typed never jumps
  into a capsule. The read-back line, however, updates at once for unsettled words.
- Typing is debounced like the text search (80 ms); `understand` and `search` run together and the leftover words are
  searched again for documents only when they differ from what was typed. Rows stay on screen until the new reading
  arrives, so typing does not flicker. An old daemon, the demo daemon or an error means plain text, silently (the
  palette works as it did).
- **Delete** in an empty field turns the last capsule back into its words (Mail's search tokens). **Esc** with
  capsules turns all of them back into words and keeps the palette open; Esc again closes. (Mail's Esc clears the whole
  search; here the first Esc is the gentle undo of what Plumb read, because the capsules are Plumb's guess, not the
  person's choice. Noted for the PO.) Removed words are sent as `plain_words` so they are not read again.
- The Answer row: title, the one-line statement (when it says more than the title), the quoted reason for a decision
  ("Reason: ..."; for an idea "Why not: ..." or "Look again when: ..."), the status in words with whether it still
  stands ("Accepted · still in force", "Replaced · replaced by <title>", "something it relied on has changed" when a
  stored assumption's state is changed), and where it was written (path, date). Return opens it (the decision or idea
  page). A "why" with no decision, or a decision with no stored reason, says "No recorded reason for X" or "No reason is
  written down for this" (the PO's recommendation 4 offered an agent prompt as well; not built, see handoff).
- "Stale" in the app is "Out of date" (CLAUDE.md plain words); "superseded" is "Replaced", "reverted" is "Reversed",
  "dropped" is "Abandoned", the words Knowledge screens already use. Typing the original words still works.
- Every number and state in the read-back is a sentence, never a bare count; `partial` adds "may be incomplete" with a
  tooltip. Documents and findings counts are "not counted yet" until the first scoring pass has run.

## Spec deltas and choices to confirm
- design/ideas.palette-understanding.md 4.3 uses native `searchable(tokens:)`; the palette is a custom glass panel, so
  capsules are drawn by hand (same look, same Delete behaviour). Tapping a capsule for alternatives (other system,
  folder, "use as text") is not built; the × and Delete give "use as text".
- The Answer is shown whenever an ideas or decisions question has rows, including list questions ("ideas in Helm": the
  first open idea), as the doc's mock does.
- Only systems, not folders, are tokens (folders name their system).
- `knowledge.understand` takes no current-document context ("this", "here") and no time or author words yet.

## Revisit if
- Capsules should also form on Return, or earlier for exact full matches.
- Real repositories show system aliases (unique title words) misfiring: the alias rule is one line in `addSystem`.
