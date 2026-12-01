# Ideas (v2): project profiles, sellable packs, and a knowledge graph layer

Status: idea (PO, 2026-11-26). Not in v1 scope. v1 already has the seams this builds on: lenses as data
(`LensDefinition`), adapters, deterministic engines, the epistemic vocabulary (observed / inferred / hypothesis,
refutations), and graph tables plus `impact()` in SQLite.

## 1. Project profiles: different projects keep truth in different places

v1 quietly assumes a "normal" project, where docs describe the code and drift out of date. Real projects differ in
where truth lives and in what knowledge even is:

| Kind of project | Where truth lives | What knowledge mostly is | What goes wrong |
|---|---|---|---|
| Decompiling / reverse engineering | the binary | hypotheses ("sub_4012 is probably the CRC routine"), names, evidence | guesses harden into facts; names are lost on re-decompile; notes contradict each other |
| Greenfield | the plan, spec and decisions; code is catching up | intent, decisions, open questions | built ≠ planned; fast decisions forgotten; agents work from stale plans |
| Legacy / modernisation | the old code (docs are old and wrong) | implicit, tribal, buried in history | "why is it like this?"; hidden dependencies; half-finished migrations |

A **lens** changes presentation only. A **profile** changes how Plumb reasons. It is declared as data, like a lens:
- **Default trust:** legacy treats old docs as suspect; greenfield treats the spec as the authority, so code that
  differs from it is the drift.
- **What freshness means:** in greenfield, a doc ahead of the code is a plan, not stale.
- **Knowledge kinds:**
  - reverse engineering: hypotheses with confidence and evidence, a naming map, "how much is understood";
  - legacy: "Chesterton's fences" (odd code whose reason sits in history), migration progress, dead routes;
  - greenfield: planned vs built.
- **Questions:** each profile seeds the Questions gallery, e.g. "Which functions are still unnamed?", "What is planned
  but not built?", "What still uses the old auth?".
- **Today emphasis and wording.**

Profiles are **detected, then confirmed**: young repo with many plans → greenfield; long history and old frameworks
→ legacy; decompiler output, addresses and `sub_` names → reverse engineering. A repo can hold several at once (a
legacy app mid-rewrite), and they change over time (every greenfield project becomes maintenance).

Why this fits Plumb in particular:
- reverse engineering needs exactly the discipline Plumb already has (hypothesis vs observed, refutations), and
  carrying notes across a re-decompile is the same problem as re-attaching doc identity across renames;
- legacy is the largest market;
- greenfield is how we build Plumb itself.

## 2. Packs: the unit we sell

A **pack** bundles what a profile needs: adapters (new file kinds and tool exports), rules (engines and finding
rules), knowledge kinds, question sets, profile and lens definitions, and capsule templates. Packs come in layers:
- **Ecosystem packs:** Ruby/Rails, Go, Python, Java/Spring, PHP and so on. They know each ecosystem's conventions,
  manifests, doc locations, framework idioms and common drift (e.g. Rails routes vs docs, Go package docs, OpenAPI vs
  handlers).
- **Project-type packs (larger):** Greenfield, Legacy modernisation, Reverse engineering, and later others
  (compliance-heavy, monorepo platform teams, SDK/API products, data and ML pipelines).
- **Organisation packs:** a customer's own rules, vocabulary, ADR format, architecture standards and review
  policies, written by the customer or by us as a service.

Business shape: v1 ships the core plus the essentials free or in the base price. Enterprise customers buy
project-type packs and organisation packs, perhaps with a pack SDK so their platform teams can author their own.
A community catalogue can come later.

Rules that keep packs safe and the core honest:
- packs are data plus sandboxed, deterministic rules; they never write repositories and never call the network
  unless the customer allows it;
- every finding still carries its basis and rule id, so a pack's output is as explainable as the core's;
- packs declare a version and the schema they need; derived data stays disposable, so uninstalling a pack costs
  nothing;
- the anti-hiding rule still applies: no pack may hide Critical or High findings.

## 3. A knowledge graph layer

Plumb is already a knowledge graph stored in SQLite: nodes (docs, sections, symbols, files, decisions, claims,
systems) and edges (links, mentions, implements, supersedes, refutes), with `impact()`, components and islands. At
single-repo scale (even 100k nodes), SQLite plus in-memory graph code handles this. It also keeps the v1 properties:
one local file, no server, byte-identical rebuilds.

What a graph layer adds:
1. **Path explanations:** "how is the checkout page connected to the payments decision?", shown as a chain of
   evidence.
2. **Graph algorithms:**
   - centrality: the most load-bearing doc (if it is wrong, most breaks);
   - community detection: systems found by connection rather than folders;
   - authority propagated along links.
3. **Graph-guided answers (graph RAG):** for "how does the git stuff work?", walk system → source-of-truth docs →
   decisions → code, then answer from that connected slice. That is usually far better than plain similarity search,
   and it is a natural upgrade for Ask and capsules.
4. **Cross-repo graphs:** an organisation-wide knowledge graph across hundreds of repos (enterprise).
5. **Pack-defined graph:** profiles and packs add their own node and edge kinds, e.g. "hypothesis about function"
   with confidence, or "migrated / not migrated".

Options:
- **Keep SQLite and add a graph layer in Go (preferred first step):** traversal, paths and algorithms in memory over
  the existing tables. No new storage engine, no new dependency, and determinism is preserved.
- **GraphQLite** (github.com/colliery-io/graphqlite): a SQLite extension that adds openCypher queries (MATCH,
  CREATE, MERGE, …; about 98.5% of the openCypher TCK) and graph algorithms (PageRank, Louvain, Dijkstra, A*,
  BFS/DFS, components, centrality). Single file, no server, MIT, v1.0.0 (Nov), mostly one maintainer.
  - It is very close to our model.
  - Its bindings are Python and Rust only; it has no Go binding.
  - Our backend uses `modernc.org/sqlite` (pure Go, no cgo), which may not load C extensions at all. Using it would
    likely mean a cgo build or a separate SQLite driver.
  - Worth a spike: can it run over our own tables (or a derived graph file), and is it deterministic? Its Cypher
    could also become the query language power users and packs write rules in.
- **A server graph database** (e.g. Neo4j) only for a hosted, organisation-wide enterprise tier, where scale and
  multi-user access justify a server.

Recommendation: start with the in-process graph layer over SQLite, and expose path explanations and graph-guided
Ask first. Spike GraphQLite when packs need a rule and query language. Keep any graph database server for the
enterprise organisation tier.

## Open questions

- Which pack do we build first as the showcase: Legacy (biggest market) or Reverse engineering (most distinctive)?
- Pricing: per seat with packs as add-ons, or packs inside tiers?
- Do customers author packs in data only, or also in a rule language (Cypher, or a small DSL)?
- How do profiles interact with lenses in the UI: one picker, or profile per repo and lens per window?
