# Before the new project starts: what Plumb must settle first

Written 2026-11-27 for the PO and the next lead. Audience: the people who decide what the new greenfield repo
looks like on day one, and the lead who runs the Plumb tasks below.

Method: four audits of what the code does today (not what the specs say), plus the planning material for changes
that are approved or likely. Evidence is cited as file:line under backend/internal unless said otherwise. Test
health is out of scope here; the PO asked for fundamental product issues only.

## 0. The short version

Plumb reads a repository's existing conventions. It asks the repo to declare nothing and writes nothing into it.
That is good: the new project needs almost no Plumb-specific files. The flip-flop risk is elsewhere, in seven
places where Plumb has two answers, a silent bug, or no answer yet, to a question the new repo must answer in its
first commit:

1. where decision records live and how they are keyed;
2. frontmatter: which keys mean something (today: none, because of a bug);
3. which folder names and link forms mean something;
4. how "systems" are declared;
5. which commit trailers are honoured;
6. where human judgments live (today: one Mac's ledger, nothing in the repo, not exportable);
7. how a repo gets registered and how agents are wired (hooks, MCP, binaries).

Items 1 to 5 decide the shape of every document and commit the new project will ever write. They cost a day or two
to settle now and would cost a repo-wide rewrite later. Items 6 and 7 decide whether the new project gets any value
from Plumb in its first weeks at all.

An eighth finding is about Plumb itself: Plumb's own repository and the swarm kit that will build the new project
both use conventions Plumb does not understand (root `decisions/`, `design/`, `handoffs/`, `Agent-Task:`). Whatever
is settled below must be applied to the kit, so the new project is born conformant.

## 1. MUST do before the first commit of the new project

### T1. One decision-record contract (location, filename, frontmatter, key)
- **Today, two recognisers disagree.**
  - The ADR adapter claims Markdown under `/docs/adr/`, `/docs/decisions/`, `/architecture/decisions/` or `/adr/`
    (adapters/adr/adapter.go:55), or files named `ADR-n…` / `NNNN-…` with an ADR heading. Only this path yields a
    decision entity: key `adr:<number>` (adapters/adr/decision.go:55), options, supersession edges, assumptions
    ("still true"), and the decision watches landed today (dw-01/dw-02).
  - `list_decision_docs` and the intent classifier treat any directory segment named `decisions` as decisions
    (service/knowledge/decisions.go:134, engines/intent/classify.go:247). Those files get no key, no options, no
    watches. A root `decisions/` folder is on this weak path.
  - Plumb's own repo and the swarm kit write `decisions/<task-id>-<slug>.md` at the root
    (~/.claude/skills/swairm/kit/README.md:35), unnumbered. Unnumbered files get no decision record at all
    (adapter_test TestNoDecisionWithoutNumber). So Plumb's own decisions never get watches.
- **Keys are fragile.** The key is the leading digits of the filename. Date-prefixed names collide: `2026-11-27-x.md`
  and `2026-11-28-y.md` both become `adr:2026` (decision.go:20, confirmed by probe). `adr:0003` and `adr:3` differ.
  Renumbering or renaming changes identity and orphans judgments. Status words are a fixed list (accepted,
  proposed, superseded, rejected, deferred, reverted); "deprecated" is read as unknown.
- **Decide and write down:**
  - the one folder (recommend `docs/decisions/`), the filename rule (`NNNN-short-title.md`, zero-padded, no date
    prefix, never renumbered), the headings the adapter and tripwires read (`## Status`, `## Context`,
    `## Decision`, `## Consequences`, `## Considered Options` with `chosen`/`rejected`/`deferred` outcomes), and the
    supersession phrasing (`Status: Superseded by ADR-0009`, `Supersedes ADR-0003`);
  - whether the adapter should also claim a root `decisions/` folder and what an unnumbered or date-named file
    gets. Either change the adapter (one list, adapter.go:55) or change the kit. Not both ways;
  - whether a frontmatter `id:` should override the filename number. No stable-id field exists in code. If one is
    wanted, it must exist before the new repo's first decision, or every early decision gets re-keyed;
  - fix the date-prefix collision either way (or refuse dated names loudly). Silent key collisions merge unrelated
    decisions.
- **Why now:** every decision the new project writes is permanent history. The key is the identity Plumb attaches
  watches and judgments to.

### T2. Fix frontmatter end to end, then freeze the schema
- **Frontmatter does nothing today.** The index stores a document's frontmatter as `{"format","range","fields":[…]}`
  (markdown/doc/frontmatter.go:24, indexer/content/map.go:51). The derive engines unmarshal that string into a
  flat `map[string]any` and read `fm["type"]`, `m["status"]`, `supersedes` (indexer/derive/eng_intent.go:103,
  eng_authority.go:207, eng_lifecycle.go:198,325). The keys are never found. A probe doc with `type: decision`
  and `status: accepted` classified as `other` with status "". Unit tests pass because they inject flat JSON by
  hand (eng_intent_test.go:89). Only the ADR adapter and `list_decision_docs` read the real shape, so `status:` and
  `title:` work in ADR files and nowhere else.
- **Consequence for an AI-built repo:** agents will dutifully write `type:`, `status:`, `supersedes:` on every doc
  and nothing will happen; the day the bug is fixed, every document's intent, lifecycle and authority flips at
  once. Both outcomes are flip-flop.
- **Parsed but unused keys:** `tags`, `owner`, `created_by`, `decision`, `last_verified`, `verified_commit`, `date`
  on non-ADR docs (markdown/frontmatter/typed.go:19-31; only `Title` is consumed, parse/finish.go:177). `id` and
  `system` are not read at all.
- **Decide and write down:** the frontmatter schema v1 the new repo writes (recommend exactly: `title`, `type`,
  `status`, `date`, `supersedes`, `superseded_by`; nothing else until it has a consumer), the accepted value words
  (classify.go:189-199; lifecycle/classify.go:86-120; authority/rules.go:66), and fix the shape mismatch before the
  new repo's first commit so the schema is true on day one.
- **Why now:** cheapest fix in this list, and the one with the widest blast radius if it lands later.

### T3. Freeze the folder, filename and link vocabulary, and publish it as one page
- **Today the conventions exist only in code.** Directory words: `adr`, `decisions`, `rfcs`, `specs`, `plans`,
  `research`, `investigations`, `notes`, `sessions`, `scratch`, `meetings`; archive words `archive`, `old`,
  `deprecated`, `attic`, `_archive` (classify.go:246-251, lifecycle/rules.go:26). Filename stems `README`,
  `CHANGELOG`, `AGENTS`, `CLAUDE`, `TODO`; tokens `PLAN`, `SPEC`, `DESIGN`, `SETUP`, `API`, `SESSION`, `NOTES`.
  `design/`, `docs/`, `ideas/`, `handoffs/` mean nothing. Documents are only `.md`, `.markdown`, `.mdx`; `.txt`,
  `.rst`, `.adoc` are not documents. Default skip folders include `build`, `dist`, `target`, `vendor` at any depth
  (core/settings/schema.go:124), so a docs folder with one of those names vanishes silently.
- **Traps for AI-written docs:** sibling files whose stems differ only by `v2`, `final`, `draft`, `copy`, `new`,
  `old` or a date are treated as one version family and the loser is penalised (engines/families). Wikilinks
  `[[name]]` resolve by unique filename stem only; `[[folder/name]]` does not resolve (gmext/wikilink.go,
  linkres). Relative Markdown links resolve GitHub-style, case-sensitive; a case mismatch is a finding. Orphan
  detection treats `README*` (two levels deep), `docs/index.md`, `SUMMARY.md` and agent files as roots
  (engines/refs/roots.go:14-60); anything not linked from them is an orphan.
- **Decide and write down** a one-page, versioned "Plumb-ready repository" contract in Plumb's docs, surfaced in
  the app (a non-technical user cannot read Go): recognised folders, frontmatter (T2), decision rules (T1), link
  syntax, naming traps, agent-instruction files, commit trailers (T5), `.plumbignore`.
- **Then make the swarm kit default to it:** `AGENT_PLANS_DIR`, the handoffs folder (recommend `docs/notes/` or
  `docs/sessions/`, which classify as session notes), the decisions folder and the handoff template's frontmatter.
- **Why now:** this is the page the new repo copies on day one. If it is written after, the repo was laid out by
  guesswork.

### T4. Decide how systems are declared
- **Today systems are inferred only.** Module roots from manifests (go.mod, Package.swift, package.json,
  Cargo.toml, pyproject.toml), else directories with at least 6 source files and 1 to 40 percent of the repo
  (engines/subsystems/derive.go, rules.go). A docs-only repo has no systems. The key is the root path slug.
  Overrides (rename, merge, split, not-a-system) live in the ledger, not the repo. Docs attach to a system by
  living under it, or by linking to or mentioning its path (weight 0.25 or more). Graph edges come only from
  document links (engines/sysgraph). A per-system canonical doc is never written.
- **The spec promises a repo declaration** ("repo declarations > ledger overrides > inference", APP_DESIGN P2) but
  no format exists and no code reads one. `decisions.subsystem_key` is never written, so a system page lists no
  decisions.
- **Decide:** either commit to "folders are systems" for v1 and say so in the T3 contract (a greenfield repo can be
  laid out to match), or define the declaration now (recommend: a README in the system's root with frontmatter
  `system:` and a first sentence as summary, which also feeds the gallery card). Pick one.
- **Why now:** the new repo's top-level layout is decided in its first week and is the most expensive thing to
  change later.

### T5. Fix the commit-trailer vocabulary
- **Today Plumb keeps three trailers:** `Co-Authored-By`, `Decision`, `Docs-Not-Needed` (git/history/trailers.go:8;
  commitmsg/rules.go:37,46). Agent attribution needs the Claude `Co-Authored-By` or the "Generated with [Claude
  Code]" body line (engines/attribution). The kit writes `Agent-Task:` and `Status:`; Plumb reads neither. The
  commit adapter's `.plumb/commits/` prefix (commitmsg/adapter.go:29) is virtual and never on disk.
- **Decide:** the trailer set for AI-built repos (keep the three; decide whether `Agent-Task:` should mean
  something to Plumb, for example linking a landed task to its handoff and plan), and put it in the kit's land
  message and in the T3 contract.
- **Why now:** commit messages cannot be fixed later without rewriting history, which breaks document ids (T8).

### T6. Decide where human judgments live, and reserve the repo-side file
- **Today every judgment** (verified, archived, system renames, decision-watch switches, refutations) lives only
  in `ledger.sqlite` on one Mac. There is no export or import. `.plumb/annotations.json` (APP_DESIGN §9.5) is not
  built; nothing references it. Removing and re-adding a repo mints a new random id and orphans its judgments,
  although a code comment claims they re-attach (daemon/settings.go:347). `last_verified` in frontmatter is parsed
  and ignored.
- **For an AI-built project this is the product.** The human's "this is still true" is the one input agents cannot
  fake. If it cannot move between the PO's machines, or survive a repo re-add, it is a toy.
- **Decide:** the v1 answer to shared judgments (opt-in `.plumb/annotations.json` after a diff preview, or ledger
  JSONL export/import, or "one machine, backed up" said honestly in the UI). Reserve `.plumb/` in the new repo's
  policy either way, and fix the re-add orphaning or state it in the UI.
- **Why now:** if `.plumb/` arrives later it changes what the repo commits and what agents must never touch.

### T7. Build the minimum registration and agent-wiring path, and decide what lives in the consuming repo
- **Registration is unbuilt.** The only way to register a repo is `plumbd -repo <path>` or `$PLUMB_REPOS` at
  daemon start (cmd/plumbd/standalone.go:21-37). There is no `repos.add` op, no `plumb add`, and the Add Repository
  menu command has no handler (PlumbShell CommandRegistry.swift:203). The shipped LaunchAgent passes no `-repo`, so
  the installed app cannot register anything. The daemon's error text tells users to run `plumb add .`, which does
  not exist (service/knowledge/target.go:31).
- **Agent wiring is hand-made and machine-specific.** Hooks are four entries in `.claude/settings.json` pointing at
  `$HOME/.plumb-dogfood/...`; `plumb hooks install` and `plumb doctor` are not built. `plumb mcp` needs a mandatory
  `--socket` (mcp/door.go:34 says the default "arrives with M8"). The `core` tool set is 3 tools of the 14 the
  design names (mcp/bridge.go:36-41); write-back tools (`report_session`, `register_decision`, `supersede`) do not
  exist and the agent principal is read-only. `plumb` and `plumb-hook` are not in the app bundle; only
  `make dogfood-up` builds them. The hook's hello is a hand-written string (hook/client.go:120): the lead-148 outage
  (every hook silently rejected) had no test and will recur on the next required field.
- **Decide:** whether Plumb configuration is ever committed into a consuming repo. Recommendation: no. Plumb owns
  install: binaries on PATH, default socket under the data dir, user-scope hooks, repo registration by the app or
  `plumb add`. The consuming repo then carries nothing but its documents. If the answer is "yes, commit it", fix
  the shape first (relative paths, `${HOME}`, no dogfood dirs).
- **Build before day one:** `repos.add` plus `plumb add .` (or the app's Add Repository), a default socket path,
  and one install recipe that puts matching `plumbd`, `plumb`, `plumb-hook` somewhere stable. The rest of the
  agents plan (design/plans/agents-m8.md) can follow.
- **Why now:** without this the new project's agents reach Plumb only through a daemon hand-started in a terminal.

### T8. State the git-history rules the new repo must obey from commit one
- **Document identity is minted from git**: `d_` + hash(origin commit, origin path) (core/docuid.go:41). Judgments
  attach to that id. Squash merges and rebases are handled by the reattach engine; history rewrites are best
  effort. Plain folders work but lose timeline, authorship and drift (decisions/lead-56-plain-folders.md).
- **Rules for the T3 contract:** a real first commit (no single "import" commit that flattens origins), no
  `filter-repo` or rewrites, squash-merge is fine, renames via `git mv`, documents under 2 MiB.
- **Why now:** zero cost to follow, impossible to repair after.

## 2. SHOULD do before, or in the first weeks (not blocking the first commit)

- **S1. Secrets in git repos.** The secret-name rules (`.env`, `*.pem`, `*.key`, `credentials*.json`) are enforced
  only for plain folders; in git repos `pathfilter` runs with `NoBuiltin` (indexer/pathfilter/pathfilter.go:56), so
  a tracked `credentials.json` is parsed as config and indexed. AI agents commit such files by accident. Decide
  the rule and apply it to both paths.
- **S2. Indexing policy for swarm-built repos.** Defaults: worktrees `recent` (14 days, at most 8), branches
  `recent` (core/settings/schema.go:124-127). The PO's try-real had to run with `worktrees=none,
  branches=default`. A repo built by ten parallel agents hits the cap daily. Decide the default for this shape
  (default branch plus the current worktree) and make the app say what is and is not indexed.
- **S3. Protocol change discipline.** `openrpc.json` changed 16 times in two days with `info.version` fixed at
  1.2.0 and no breaking-change check; `internal/mcp` tests no longer compile because the catalogue grew. Add a
  catalogue diff gate and bump the minor on every additive change, or the new project's agents break on every
  Plumb upgrade.
- **S4. Two daemons, one data dir.** No inter-process lock exists; two `plumbd` with different sockets on one data
  dir would both write the ledger. A guard is cheap.
- **S5. Dogfood Plumb's own repo to the new contract** once the PO wants it back on (switched off today at the
  PO's request; copies in `.mcp.json.disabled` and `.claude/plumb-hooks.disabled.json`). Plumb not understanding
  its own `decisions/` is the clearest demonstration that T1 to T3 are needed.
- **S6. Decisions in plain document sections.** The `doc:<uid>#anchor` decision source has a key format and merge
  rank but no producer (store/decisions.go:183). Most decisions in AI-written design docs are sections, not ADRs.
  Decide whether v1 extracts them or says it does not.

## 3. Day-one conventions for the new repo (given Plumb as it is today)

Until T1 to T5 are decided, this is the layout Plumb understands best right now:

- `docs/decisions/NNNN-title.md`, first line `# ADR-NNNN: Title`, `Status: Accepted` line or `## Status`, `Date:`
  ISO, sections `## Context`, `## Decision`, `## Consequences`, `## Considered Options` with each option marked
  chosen, rejected or deferred (rejected and deferred options become watches). Supersede with
  `Status: Superseded by ADR-NNNN` and a `Supersedes ADR-NNNN` line. Never renumber, never date-prefix.
- Assumptions in a decision's Context phrased with because/since/given/assumes/until, naming the checkable thing
  in backticks (a path, package or version). That is what "still true" tracks.
- `docs/specs/`, `docs/plans/`, `docs/research/`, `docs/notes/` (session notes and handoffs), `docs/archive/`.
  Frontmatter `title`, `type`, `status`, `date` only; expect it to do nothing until T2 is fixed.
- Code laid out so each intended system is a module root or a top-level folder with at least 6 source files and a
  README whose first sentence is its summary. System docs link to or mention the system's path; link documents
  across systems explicitly.
- One root `CLAUDE.md` or `AGENTS.md` with real commands and real paths, linking the key documents, with `@path`
  imports instead of copied blocks and absolute rules scoped to a place or condition.
- A `README.md` and `docs/index.md` that link every document (orphan roots). GitHub-style relative links with
  correct case; wikilinks only by unique filename stem. No `-v2`, `-final`, `-draft`, `-copy` siblings.
- `.plumbignore` for generated and vendored folders. No docs folder named `build`, `dist`, `target` or `vendor`.
  No `.plumb/` directory. No absolute or per-machine paths in anything committed. No tracked secret files.
- Commit trailers `Co-Authored-By:` (keeps agent attribution), `Decision:` where a commit decides something,
  `Docs-Not-Needed:` where a code change deliberately leaves docs alone.
- Real git history from the first commit; squash-merge via the kit is fine.
- Do not script the `plumb` CLI or any MCP tool beyond `search`, `get_document`, `list_decision_docs`.

## 4. Things found on the way (not product issues, for the lead)

- Working tree at writing has uncommitted edits in backend/internal/engines/instrules/{conflict.go,edge_test.go}
  (23:01 today, not from this session) and a locked worktree `.claude/worktrees/agent-…` on branch
  `rules-catalog-pane`. Another session is editing on master's checkout. Session markdown-doc-app-ea is starting
  two swarms (tests owed; quality-audit qa-01..12) and has been told about the disabled dogfood files.
- Three stale `plumb mcp` bridge processes and one orphan `plumbd` (pid 17729, since 14:07, on .build/plumb-data)
  are running; the reaper is authorised for the latter.
- Red at writing besides what the handover lists: `core/settings` TestLayersAndLock, and `internal/mcp` tests do
  not compile (stub lacks DecisionsGet).
