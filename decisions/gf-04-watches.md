# gf-04: suggest a watch only for a distinctive term (narrows dw-01)

Source: design/plans/greenfield-detection-report.md, decision D3 and work package WP4. Date: 2026-11-28.

## What changes

**This narrows dw-01** ("every decision is checked from day one"): some decisions now get **no automatic watch**.
A decision is still checked from day one when Plumb has something worth checking for. When it has nothing, the Mac
app already says "Plumb has nothing to watch for on this decision yet. Add your own below." A person's own watches
are untouched: any word, on any decision, never dropped.

Why: on a new project's repository Plumb suggested 77 watches per snapshot, 75 of them a single ordinary word
("files", "order", "another"), and 17 of 22 decisions said "Something this decision relies on has changed" on day
one. A watch that fires on ordinary words teaches people to ignore the signal.

## Rules (engines/tripwires)

**4a. A title word must be a distinctive term.** Applies only when the option has no subject tokens (the title is
the only source). Subject tokens keep the older rule (`MinKeywordLen` = 5 letters, not a stop word). A title token
becomes a watch only when one of these holds, and it is not a stop word:

1. it is in the lexicon: a package watch (unchanged);
2. it has a digit, a hyphen or an underscore and at least `MinTermLen` (3) characters: `gap-filler`, `issued_time`;
3. it has a capital letter after its first character and at least `MinTermLen` characters: `TimescaleDB`, `VPS`;
4. it starts with a capital letter, is not the title's first token, the text before it does not end in `.`, `:`,
   `?` or `!`, and it has at least `MinNameLen` (4) characters: `Rust` in "Another language (Rust, for example)";
5. the title has at most `MaxShortTitleTokens` (2) tokens and the word has at least `MinNameLen` characters:
   `Dagster`.

Everything else is dropped. Patterns stay lower case. Import paths and globs in a title are read as before.

**4b. A word the repository uses everywhere is dropped.** The tripwires engine reads the snapshot's documents
before it stores the watches. A suggested keyword watch whose word is in more than
`CommonWordLimit(documents) = max(CommonWordMinDocs, ceil(CommonWordPercent% × documents))` = max(3, ceil(10%))
documents is dropped (whole word, any case, the same test as `tripwires.Check`, through `tripwires.TextsWithWord`).
Dropped watches are **not stored** in `decision_watches`, so the app never lists a watch that cannot be useful.
Package, import and path watches are never dropped this way. The kept watches are numbered again (ordinals stay
contiguous). A person's switch for a watch that is now dropped becomes that person's own watch as left (on or off),
by the existing `Effective` rule.

**4c. A hit says where it is.** The finding's subject stays the decision; its path is the file of the hit
(`findings.subject_path`). The fingerprint reads only the rule, subject key and evidence key, so triage state is
kept.

**4d.** Tripwires engine version 5 → 6 (its output changes).

## Not in this change

Multi-word phrase watches, and skipping a line that cites the decision (`ADR-0012` or its file name). Both are
listed as follow-ups in the report.

## Cost

One extra pass over the document texts only when some suggested watch is a keyword (the same texts the check reads
next, loaded once). Identifier-only words are counted in one pass per text; words with a hyphen are searched text
by text. With no watch on and no keyword suggested, no document bytes are read, as before.
