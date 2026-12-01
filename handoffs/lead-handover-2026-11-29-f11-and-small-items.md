# Lead handover 2026-11-29: F11 and the small repo-fit items (session markdown-doc-app-cf)

This continues `handoffs/lead-handover-2026-11-29-repo-fit.md` (background, and how to test on a scratch daemon).

## Landed (one squashed commit on master: "F11 answer quality, decision watches, rules see uncommitted documents")

| What | Rule now | Main code | Test |
|---|---|---|---|
| F11 P1-P4, get_context rules for a path | "When X: do Y" is a directive. A capsule leads with the instruction-file rules that name the path. A name or list of names is not a constraint. Example, fixture and test-vector files are not support. Line 0 is not a location | `markdown/directives/cue.go`, `indexer/query/capsule_area.go`, `capsule_corpus.go`, `engines/capsule` | `tests/integration/capsule_constraints_test.go` (four states), `indexer/query/capsule_area_test.go` |
| F11 P5, get_authoritative | A topic must match a title, file name or heading. Only a title or file-name match can be the source of truth. "Contested" always names both documents. The base score term is never a reason. A document's own path makes it lead. Asked about one document, a dispute between two others is not about the answer. "No document has this in its title, file name or headings", not "nothing covers this" | `service/knowledge/authority.go`, `corpus.go` | `service/knowledge/authority_messages_test.go` (four states), `authority_contest_internal_test.go` |
| §3.4 watches + fx-03 | Every check row names its file and line. A sentence that names the decision by id, or by a title of four or more words, is not a hit. TestM89TripwiresKeywordWatchReadsCodeSymbols passes | `engines/tripwires/cites.go`, `cli/check.go` (`rowPlace`) | `engines/tripwires/cites_test.go`, `cli/check_watch_row_test.go`, `tests/integration/decision_watch_uncommitted_test.go` |
| §3.5 uncommitted documents | Every rule that re-reads a document's text or structure reads an uncommitted one from the copy's own file (`docRead`, `docOutput`, `docBytes` in `indexer/derive/gone.go`) | 15 derive engines | `tests/integration/doc_bytes_uncommitted_test.go` (four states) |

**Engine versions bumped** (one full re-derive after install):
- claims 2, claimrules 3, dups 2, factcheck 2, instrules 5, refutation 2, safety 2, subsystems 3;
- decisions 3, divergence 3, ideas 4, instructions 2, lifecycle 4, tripwires 7;
- capsule 2, agentinstr 2, `instructions.directive@2`.

**Checked on a scratch daemon on a fish-mfd clone** (build 74debe02 + 491e2ed7):
- `get_context core/units.py` leads with CLAUDE.md's unit rule and includes the units README, with no table cells and no example-file support;
- "run log" names the run log;
- "ingest" names the ingest pipeline spec, not the index;
- ADR-0031's own path leads, with "Start with ...".

**§3.6 settled.** Links (`relationships`) and `facts` are stored in full for a checked-out copy (2008 and 21 rows, the same as the default branch), so the F2a bug does not recur there.

## Not fixed (in rough order of value)

1. **get_context still lists plain sentences as constraints** after the real rules: notes, run logs and plans that only mention the path. Prefer statements with a rule form (a directive, a "must" or "only"), or rank them after the documents' own rules. Look in `indexer/query/capsule_area.go`.
2. **get_context "Source of truth" for an area** named `docs/specs/events-model.md`, an unrelated spec, first for `core`. Apply P5's rule: only a document whose title, file name or path names the area. Look in `indexer/query/capsule_corpus.go`.
3. **get_authoritative limits:**
   - an index page is detected as "the topic only in headings", not as "links to everything";
   - a topic matches the file name, not parent folders;
   - there is no stemming.
4. **A watch hit on a mention used only as an example** (a writing guide that names PostgreSQL) still fires.
5. **Tests still missing:**
   - watches reading uncommitted documents (f132ab22) is unproven, because a full index caches the bytes first; it needs a derive-level test with an empty cache;
   - claims, divergence, ideas and decisions have no assertion of their own for uncommitted documents.
6. **A linked worktree outside the repository folder** is not found by the daemon's `Resolve`.
7. **A local branch overlay has no links** (refs/heads/master with a base: 0 rows). This matters only if a tool answers for a branch nobody has checked out.
8. **Slow tests, warnings only:**
   - `service/knowledge` took 46 minutes at a load of about 10, and its test process sat near 0% CPU;
   - the full `service/lists` package has not been run on a quiet machine.
9. **The owner's six questions** (repo-fit handover §4) were put to the owner on 2026-11-29 and have not been answered.

## Swarm

- pf-11 (still reading never ends) and fq-11 (host names as symbols) are filed.
- fx-03 is done by this work.
- Tickets held for this work's files (ac-03, df-02, fp-52d, fp-47b) were released by `swairm msg conductor` on landing.
