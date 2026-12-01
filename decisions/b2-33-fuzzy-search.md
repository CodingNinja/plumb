# b2-33: Alfred-style search for knowledge.search (⌘K palette and the agents' MCP `search`)

PO 2026-11-27: "We should do fuzzy find like Alfred."

## Decisions

1. **Two sides, one ranking.** `knowledge.search` merges two sources:
   - **Names** (document titles, file paths and names, section headings, system, decision and idea titles) go through
     `knowledgesearch/fuzzy`. Each query word must appear as a subsequence of the name, and its first letter must land
     on a word start (start, after space `_` `-` `.` `/`, a camelCase capital, a digit after a letter). The score
     favours word starts and slashes, contiguous runs (a run keeps the bonus of the letter it starts on), short gaps and
     short names, fzf-style. "apds" finds APP_DESIGN.md, "sysp" finds "System page", "storage boundry" finds "Storage
     boundary" (a missing letter is just a gap). Typo tolerance for words of 4+ letters: one swapped pair, or one extra
     or wrong letter (drop one query letter). It runs only when the exact pass found fewer than `limit` names.
   - **Text** goes through FTS5. Every word of 3+ letters is a prefix term (`"palet"*`); shorter words stay whole
     words, because a one-letter prefix read most of the vocabulary (1.3 s at 1M sections). Phrases in quotes stay
     exact. If every-word finds fewer than `limit` hits and there are 2+ words, a second any-word (OR) query follows
     and ranks lower. That fixes ag-00: agents' long queries no longer come back empty.
2. **Tiers, Alfred-like, stable:** picked before > names by word start or initials > text with every word > names
   with letters in order > text with some words > names only with a typo. Within a tier the score decides, then the
   internal key. A section found both ways is one hit, carrying both highlights and both reasons. Small kind weights
   between equal names: title > system/decision/idea > heading > path. A match in the file name gets +12.
3. **Scale.** No per-keystroke row scans:
   - The name index is per repository and content-addressed (`contentNames`): parallel slices of a 64-bit char mask
     and a word-start mask per name (16 bytes read per name before any text), scanned in parallel chunks with a
     per-worker top-k.
   - A per-snapshot `view` (docs, paths, systems/decisions/ideas) is keyed by snapshot key, tip, generation and
     indexed time. Catch-up of the projection, and the loading of new contents' names (`SearchIndex.Names`), run once
     per view until nothing is left to project. Before this, every keystroke paged every snapshot document and checked
     projection.
   - Bound: 4M names, then the index resets and reloads lazily. Not measured on a real large repository.
4. **Seam 5 (text once per content).** The FTS projection already stored rows per content oid, shared by every
   snapshot, branch and worktree. The name index follows it: one entry set per content oid, and a snapshot is only a
   visibility filter (`view.byOID`). Cross-branch search later means passing a union of views, with no new storage.
   Paths are per snapshot (the same content can sit at different paths), so they live in the view.
5. **Learning (picks).** `knowledge.recordPick {query, id, kind}` is an idempotent write (the protocol's area rules
   need a write to carry an idempotency key). It upserts (repo, query prefix, item) for every prefix of the
   normalised query, in **cache.sqlite** `search_picks` (migration 0002, a deviation from the spec block; never the
   ledger; losing it only forgets). Each prefix keeps its 20 most recent items. Frecency is count × 2^(−age/14 days).
   Hits picked for the typed query go first, with `why.priors: ["picked"]`. A picked item must still match the
   query and be in the top 2×limit before the boost.
6. **Wire.** New optional members: `highlights {heading,title,path,snippet: [{start,end}]}` in Unicode code point
   offsets, after control characters are stripped; `why.match` (for example "heading: initials, text: all words").
   New result and filter kinds: system, decision, idea (id = key, heading = title). Snippet ranges mark the typed
   part of a prefix word.
7. **Palette.**
   - The daemon's rows come first in each section, in its order, with its highlights. A local row with the same id is
     shown once.
   - Removed: the whole-word workaround (asking again without the last word) and the client-side title boost.
   - Document titles are matched on this side only when the daemon is not asked (`/` prefix, offline, no checkout).
   - Systems, decisions and ideas still match locally for instant rows; the daemon's rows replace them on arrival.
   - Opening a row calls recordPick (fire and forget).

## Measured (synthetic, M-series under load 16-18; timing only warns)
- Names, 1.2M names (1M headings + 100k paths): palet p50 6.3 ms/p95 7.1; apds 6.5/6.9; sysp 11.6/12.7;
  "storage boundry" 0.6/0.9; "s" 23/24.
- FTS, 1M sections: palet 56/99 ms; "design system" all-words 16/19, any-words 106/110; "storage boundry" any 56/58.
  Any-word over common words is the slow path. A `prefix='3'` FTS5 option (index migration) or bounding the OR
  query is the follow-up.

## Revisit if
The palette moves systems/decisions/ideas fully to the daemon (drop the local catalog match); cross-branch search
(union of views); a hosted search backend (seam 2: tiers and the name index sit above `SearchIndex`).
