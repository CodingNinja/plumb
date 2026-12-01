# m89-05: M8 core read tools over existing engines (2026-11-28)

**Context.** §12.2.1 names nine core read tools; M8a shipped `search`, `get_document` and `list_decision_docs`. The
query layer (`internal/indexer/query`) already answers prior-rejection and impact, but only through
`query.Service`, which needs the `files.Files` bundle the service kit does not expose.

**Decisions.**
1. **Store-based door into the queries.** New file `indexer/query/stores.go` (lead grant, PO-approved):
   `ImpactOver`, `ChangedPaths`, `CheckPriorOver` run the same code as the Service methods over store readers. The
   knowledge ops find those readers as `service/scores` does (`kit.As` on the index handle, the repo, else built over
   the index database).
2. **`find_decisions` takes `omit_options` instead of `include_options` (spec delta).** The generated Go has no
   optional booleans, so "absent means true" cannot be told from false. `omit_options: true` gives the same answer as
   the spec's `include_options: false`.
3. **`find_decisions` ranking** is deterministic word overlap (`prior.Tokens`, a title word counts twice), at most
   5,000 decisions read per call (S10); `total` counts matches among them.
4. **`impact_of_changes`**: no arguments means the worktree's uncommitted changes (the spec's `working_tree = true`
   default); `range` is `base..tip` with a full commit id, `HEAD` or a branch/tag/remote name, resolved from the
   repository's refs (no git process). No `gate` member yet (absent, never empty): the gate engine's op is not wired.
   `limit` (1-100, default 30) is an addition.
5. **`docs_for_paths`**: reverse links only (no doc-to-doc hops), one bounded run per target, at most 50 targets;
   `line` is not served (absent). Symbol keys are passed through as graph node ids.
6. **Prior guidance text** does not name `register_decision` (the write tools are not built): "If you proceed, say what
   changed since then and cite its key".
7. **Bridge lists tools statically** and connects per call. An op the welcome lacks fails at once as "the running
   plumbd does not serve <tool> yet" instead of being hidden. Default socket: `$PLUMB_SOCKET`, else
   `<data>/run/plumb.sock` resolved as plumbd does.

8. **The last six tools (second agent, 2026-11-28).** All read stored engine output; none runs AI or git.
   - `get_authoritative`: candidates are a document's topic cluster (path is a document), the documents under a
     subsystem's roots (subsystem, or a path inside one), or documents whose title, file name or headings share at
     least half the topic's words. Ranked by stored authority (`intent` words nudge ties). The source of truth is the
     top uncontested candidate labelled `source_of_truth`, or the subsystem's canonical document; with none, two
     candidates within 10 points are `contested`. Superseded, archived and historical documents go to `avoid` (and
     superseded ones also to `superseded`). Each candidate adds `label` and `freshness` (additions to the spec row).
   - `check_freshness`: one stored doc_scores row per document; `reason` is the engine's own reason plus "Last changed
     N days ago", with the validity reason when the code has drifted ("lockfile drift" shows as validity `drifted`).
     No arguments lists the least fresh documents (an addition). `not_scored` says when the scores are not built.
   - `get_context`: the capsule engine's output via `query.CapsuleOver` (new, granted file), with the ledger's
     refutations and verifications. **`sections` is not served (spec delta)**: the engine builds whole capsules;
     `omitted` is read from the engine's "N more (get_context section=...)" lines. `capsule_id` is `<subsystem>@<snapshot>`.
   - `before_create_doc`: word overlap of title + summary with each document's title and file name (full weight) and
     headings (half), plus an exact `intended_path` match and a version-family file stem (`OVERVIEW_v2.md` ~
     `overview-old.md`). `update_existing` at 60% overlap; superseded or historical documents never trigger it. The
     spec's "FTS overlap with authoritative docs" is approximated by the search projection's names, not the FTS index,
     so a body-only match is missed (revisit with the PreToolUse guard in v1.1).
   - `get_agent_instructions`: per agent, the stored stack of the deepest directory containing the path; directives of
     those files whose scope covers the path. **Conflicts are a deterministic same-subject, opposite-modality pair**,
     not the instruction-rules engine's findings (that engine is session -0b's; a later task can read its findings).
   - `get_history`: the documents.history reads (revisions + commit attribution). **No per-commit sections, facts or
     semantic headline (spec delta)**: those engines are not built; the events carry commit, time, actor/agent,
     change kind, lines added/removed and the subject.
   - Scale: each call reads at most 20,000 snapshot documents and doc_scores rows (S10), names in batches of 1,000
     from the search projection. Not measured on a large repository.

**Revisit if** the generator gains optional booleans (add `include_options` as the spec has it), or a repository's
decision count makes the 5,000 cap visible (move the query into an fts-backed store read).
