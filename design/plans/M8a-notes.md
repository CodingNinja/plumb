# M8a notes: agents ask Plumb, the dogfood slice of M8 (lead-46, 2026-11-26)

The plan is `design/plans/M8a.json` (6 tasks). These notes cover the three tools, how they map to the spec, how M8
extends them later, the order, and the dogfood how-to.

## The tools

| MCP tool | plumb.v1 op | Spec | What M8a serves |
|---|---|---|---|
| `search` | `knowledge.search` | APP_DESIGN §12.2.1 `search` (subset) | `query`, `kinds` doc/section, `path_prefix`, `mode` (hybrid falls back to exact), `limit` 1-25 = 10 → `mode_used`, `results[{kind, id, doc, anchor, heading, snippet, line, why{terms, priors: []}}]` |
| `get_document` | `knowledge.getDocument` | §12.2.1 `get_document` (subset) | `doc` or `path`, `part` outline/section/full, `section` (anchor, or a heading prefix like `10.0`), `max_tokens` 100-8000 = 1500 → `doc`, `outline[{anchor, title, line}]`, `content` (wrapped untrusted) |
| `list_decision_docs` | `knowledge.decisionDocs` | new (a spec addition for the PO) | decision documents (`decisions/` at any depth, or the `adr` adapter's docs) with title, path, date and status when present; `query`, `status[]`, `path_prefix`, cursor, `limit` → `total`, `decisions[]` |

- **Envelope:** every result has `index {repo, worktree, branch, head, resolution, indexed_at}` and the §12.2 `trust` notice.
  - Every tool also takes `repo_path`.
- **DocRef:** `KnowledgeDocRef` is `{doc_id, path, title}` for now.
- **Absent until their engines land:** authority, freshness, intent, lifecycle, `known_non_facts`, `refuted`, `include[]` and `claim_states`.
  - These fields are absent, never zero or empty.
- **Why not `find_decisions`:** the spec's `find_decisions` returns M5 DecisionStore rows, keyed `adr:0007`-style.
  - Serving document paths under that name now would change its key meaning later, which breaks the contract.
  - So the decision listing gets its own name and stays a document listing.

## Order and dependencies

1. **Start at once:** m8a-02 (SearchIndex store; no dependency).
2. **When mp-02 lands:** m8a-01 (contract, Opus, reviewed).
3. **After m8a-01:**
   - m8a-05 (the `plumb mcp` bridge) starts at once; it is tested against a stub server.
   - m8a-03 (get_document, list_decision_docs, resolver, trust helpers) starts once mp-01 and mp-03 have also landed.
4. **Then:** m8a-04 (search op and projector), after m8a-02 and m8a-03.
5. **Last:** m8a-06 (golden transcripts, live check, dogfood wiring), once mp-05 (plumbd standalone) has landed.

**Waits for MP:** mp-01, mp-02, mp-03 and mp-05; mp-04 comes in through mp-05.

**Critical path:** mp-01 → mp-03 → mp-04 → mp-05 → m8a-06.

**Ordered overlaps (the only ones):**

- m8a-01 edits mp-02's protocol files after mp-02 has landed.
- m8a-06 appends a block to the Makefile after mp-01 has landed.
  - m5-01 also edits the Makefile; expect a rebase.

## How M8 extends them (additive only; a published contract never changes)

| Tool | Later additions | From |
|---|---|---|
| `search` | kinds decision/idea/symbol/claim (`fts_knowledge`, `fts_symbols`), `intent` and `min_authority` filters, authority/lifecycle priors in `why.priors` | M5, M4 via mp-14 |
| `search` | `refuted` and `known_non_facts` | M5 refutations |
| `search` | hybrid mode | M9 embeddings |
| `get_document` | `include[]` (claims, findings, links, history, authority), outline `claim_states` | M4/M5 adapters |
| `get_document` | DocRef gains authority, freshness, contested, superseded_by | M4 via mp-14 |
| `list_decision_docs` | may gain `decision_key` per row, linking to `find_decisions`; stays a document listing | M5 |
| new tools | `find_decisions` and `check_prior_decisions` (m5-04, m5-20), then the other core tools as their ops bind | M5/M8 |
| bridge | `roots/list` resolution, resources, the rest of the CLI, install symlinks, hooks, tokens | M8 |

The bridge needs no change for new tools: it lists `--tools core` ∩ welcome `ops[]` from the generated catalogue.

## Dogfood how-to (after m8a-06 lands)

```sh
make dogfood-up        # builds plumb + plumbd into ~/.plumb-dogfood/bin, starts plumbd on this repo's main checkout
make dogfood-status    # ready? one search round trip
claude mcp add --scope project plumb -- '${HOME}/.plumb-dogfood/bin/plumb' mcp --repo auto --tools core \
  --socket '${HOME}/.plumb-dogfood/data/run/plumb.sock'   # already committed as .mcp.json; approve it once in Claude Code
make dogfood-down
```

- **Pattern for agents:** call `search` first, then `get_document part=section` with the hit's anchor, instead of grepping the 6,000-line specs.
  - Call `list_decision_docs` before re-deciding something.
- **Read-only:** plumbd only reads the repository.
- **Data outside the repository:** the data directory is `~/.plumb-dogfood/data`.
- **Worktrees:** agents in worktrees share the daemon and see their own worktree's snapshot.
