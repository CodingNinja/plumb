# Lead handover 2026-11-29: Plumb fits real repositories (fish-mfd findings F1 to F11)

Written by session markdown-doc-app-8a, which is closed. You need only this file. It says what landed, what is
not fixed and where to start on each, what the owner still has to decide, and how to check your work cheaply.

## START HERE

**State.** Ten of eleven findings are fixed and on master, landed as one squashed commit titled "Plumb fits real
repositories: fixes for fish-mfd findings F1 to F10". The 25 original commits, one per cause, are kept on branch
`fit/repo-general-fixes` (read them with `git log master..fit/repo-general-fixes` if the squash is too coarse; the
branch was rebased onto master just before landing). Nothing is installed: `/Applications/Plumb.app` is still the
build of 2026-11-29 14:56. Nothing of this work is running: no agent, no job, no scratch daemon.

**Do next, in this order.**

1. **F11** (section 3.1) is the one finding not fixed. An unreviewed partial fix is on branch
   `fit/f11-context-quality`. Review it or redo it.
2. **"Never stops reading"** (section 3.2) reproduces on static clones, on master. It belongs to the perf stream;
   tell whoever owns `pf-*`.
3. The smaller items of section 3, in the order given.
4. Put section 4 (five product questions) to the owner. None blocks the work above.
5. When the owner installs, run the two checks of section 5 that could only be tested in unit tests.

**Spend tokens carefully. This is a rule from the owner, not a preference.** The session that wrote this file
used about 165M cached tokens in five hours and the owner stopped it. Section 8 says how that happened. In short:
hand each fix to a Sonnet agent with a tool-call budget, keep your own session for review, rebuild and re-index
once per batch and not once per fix, and stop for a handover when the token optimizer says to compact.

## 1. What this work was

The owner paired this session with the session working in `/Users/davidmann/www/fish-mfd` (`fish-mfd-ab`). That
session ran the installed Plumb against a real, agent-built repository and sent eleven ranked findings, each with
the command, the wrong output, what is true, and the general property behind it. This session found the cause in
Plumb and fixed it as a rule about repositories in general.

The principle, in the owner's words: **Plumb adapts to how repositories are; repositories do not adapt to Plumb.**
Every fix had to be stated as a general rule, fix the cause and not the finding, be checked in the other direction
(a true finding must still fire), and have a regression test on a small invented fixture, never a copy of fish-mfd.

The teammate's verification was worth more than my own. Twice it found that a fix held only in the one state I had
tested (checkout equal to the default branch). **Test every fix in three states: checkout equal to the default
branch, one local commit ahead of the remote, and with uncommitted files; plus from inside a linked worktree.**

## 2. What landed

"Verified" means the fish-mfd session re-ran its own reproduction on a build of the branch against a clone of
fish-mfd and confirmed it, in the states named above. All paths are under `backend/internal/` unless they start
with another folder.

| | What was wrong | Cause | Rule now | Main code | Test | Verified |
|---|---|---|---|---|---|---|
| F2a | Main checkout: every built folder "Not built yet (create these, do not search for them)", `get_context` "planned, 0 source files" | A checked-out copy is stored as its difference from the default branch. Six readers read only that difference, so a copy sitting on the default branch looked empty | What Plumb says about a copy is said about every file the copy shows | `indexer/derive/shown_files.go` (`shownFiles`), used by `eng_subsystems.go`, `eng_briefing.go`, `eng_decisions.go`, `eng_decisions_effective.go`; `indexer/query/capsule_corpus.go`; `service/scores/verify.go` | `tests/integration/copy_tree_test.go` `TestCopyShowsItsWholeTree` | yes |
| F2d | A tool call from inside an agent's worktree was answered from the main checkout | The worktree had no index of its own, and the repository root is a path prefix of `.worktrees/x` | The copy git says the path is in answers: its own index, else its branch's, else the default branch (named honestly). The MCP bridge puts one plain line before an answer about another copy | `service/knowledge/target.go`, `mcp/other_copy.go` | `service/knowledge` `TestResolveWorktreeInsideTheRepositoryFolder`, `mcp` `TestOtherCopyNotice` | yes (the "another copy" line only in unit tests) |
| F4 | Live notes, the documentation index and a replacing decision marked "superseded" | Any line that linked a document and used a supersession word was read as "this document against the linked one" | A supersession sentence is about what it names. It is about the containing document only when it names no other subject, or names the document itself. A partial statement ("in part", "only") is no statement | `engines/lifecycle/statement.go` (`Read`), `indexer/derive/eng_lifecycle.go` | `engines/lifecycle/statement_test.go`, `tests/integration/supersede_statement_test.go` | yes |
| F5 | Central specs "stale: N things it mentions no longer exist" | The N were folders that exist. A folder is never a row of the file list, so looking it up as a file failed | A reference to a folder is satisfied by any file under it; the resolver's "directory" match is trusted. `plumb freshness` names what it counted | `indexer/derive/shown_files.go` (`folderShown`, `directoryRef`), `eng_freshness.go`, `eng_validity.go`, `service/knowledge/corpus.go` (`signal.text`) | `copy_tree_test.go` `TestNamedFolderThatHoldsFilesExists` | yes |
| F6 | `plumb check` served an old index with no age; version identical between builds; briefing served while Plumb was down | No age in check; no build in the version; the briefing is a file written earlier | check prints when Plumb last read the repository and warns when it is still reading or the checkout is newer (`index.behind` in JSON). `plumb version` names its commit. The session briefing says first when plumbd does not answer or when it was written for another copy | `cli/check.go`, `cmd/plumb/main.go` (`buildNote`), `hook/briefing.go` (`withNotes`) | `cli` `TestCheckSaysWhenPlumbIsStillReading`, `hook` `TestBriefingSaysWhenItCannotBeTrusted` | check and version yes; briefing notices unit tests only |
| F6b | `plumb check` never showed uncommitted edits or unpushed commits | It always listed the default branch | check reports on the copy it is run in, uncommitted edits included; default branch only as a stated fallback (`index.scope`) | `cli/check.go` (`checkScope`) | `cli` `TestCheckScopeIsTheCopyYouAreIn` | yes |
| F7 | One file kept out of git on purpose produced nine "doesn't exist / was deleted" findings | The "is it on disk?" check (fq-02) existed in the rule but was never connected to the indexer | Before a path is called missing or deleted, the copy's own folder is asked. Ignore rules count even when the file is absent. A branch nobody has checked out asks the main checkout, counting only what git ignores or does not track there | `indexer/derive/disk.go` (`copyRoot`, `copyDisk`), `indexer/diskfacts`, `engines/integrity` (`KeptOutOfGit`) | `tests/integration/kept_out_of_git_test.go` (two tests) | yes, including one commit ahead of the remote |
| F8 | "X was deleted" sentences reported as dead mentions | The rule did not read the sentence | A sentence that itself says its target was deleted, removed, renamed, moved or is gone is history, not a dead end. "Old" or "the new job replaces it" is not enough | `engines/integrity/integrity.go` (`Narrated`), `indexer/derive/gone.go` (`mentionSentence`, `docBytes`) | `engines/integrity/narrated_test.go`, `kept_out_of_git_test.go` | yes |
| F9 | "Different values for the same fact" on names: `sst` and `sst_c`, `full` and `full_<u>` | The rule compared identifiers as values and split names into words, dropping a unit suffix | Two statements conflict only when they name exactly the same things and differ in a number-with-unit or version | `engines/claimrules/claimrules.go` | `engines/claimrules/samevalue_test.go` `TestNamesAreNotValues` | yes |
| F9b | "README says something different on this worktree" pairing unrelated table rows | A claim key is not unique inside a document: every row of a table of names has the same key | The values under one key are compared as a whole; only a single left-over value on each side is a change | `engines/divergence/divergence.go` (`changedValues`) | `engines/divergence` `TestSharedClaimKeysAreComparedAsAWhole` | yes |
| F10 | "Always or never rule with no limits" on bullets that open with their scope | Each sentence of a bullet was judged alone, so "Never ..." lost its bullet's "When X:" | The whole bullet scopes it: an opening condition clause, a place in backticks, or a scoping parent | `engines/instrules/blockscope.go` | `engines/instrules/block_scope_test.go` | yes |
| F1 | `check_prior_decisions` empty for everything; `find_decisions` blind to option words | Only decisions whose own status was rejected or superseded were compared, so the rejected options of accepted decisions never entered; long superseded records were drowned by their length | Every rejected or deferred option of every decision is a prior decision; a superseded decision is found by its title; `find_decisions` reads option words | `engines/prior/rank.go`, `indexer/query/prior.go`, `store/records/index/decisions_read.go`, `service/knowledge/find.go`, `adapters/adr/decision.go` | `service/knowledge/prior_from_documents_test.go`, `indexer/query/prior_options_test.go` | seen once, on an index still being read; the control that must stay empty was not re-run |
| F3 | `before_create_doc` "creating it is fine" for an existing title | Title and summary words in one bag; headings and folder names not used | The title decides by itself; a document is found by its sections and path; only a same-title document scores 1 | `service/knowledge/create_overlap.go`, `authority.go` | `service/knowledge/before_create_test.go`, `create_overlap_test.go` | seen once after the ranking fix |

Also landed, small: the CLI finds a repository reached through a symbolic link (`cli/ops.go` `holds`); check lists
a two-sided disagreement once (`collapseMirrors`); a removal names its commit beside the date; freshness says "less
than a day ago", not "today".

**Engine versions bumped** (each forces one full re-derive after install): claimrules
2, freshness 3, validity 3, lifecycle 3, integrity 2, instrules 4, divergence 2, ADR adapter 3.

**Tried on other repositories** (old build against new, same clones): a code-heavy one (etcdadm: 4135 files, 119
documents), telltale and boatctrl. On etcdadm the findings were identical and the working copy gained its systems.
On the other two, every finding that disappeared and that I inspected was false: all 91 "different values" on
telltale were names; all six "superseded" verdicts were narration, table rows or "partly superseded". Plumb's own
repository was started and stopped for machine load; **it was not checked.**

**Tests run on the final rebased branch:** `go build ./...`; every package under `internal/engines`, `cli`, `mcp`,
`hook`, `indexer/diskfacts`, `indexer/query`. Before the last rebase and the F1 merge: all of `indexer/derive` and
all of `tests/integration` except the M-prefixed tests. **Not run: the full suite, the M4/M5 evals and goldens,
the Swift packages, the Mac app.** One test fails on master itself and is not from this work:
`TestM89TripwiresKeywordWatchReadsCodeSymbols` in `indexer/derive` (decision-watch engine, after fx-02).

## 3. Not fixed

### 3.1 F11: `get_context` and `get_authoritative` answer quality (the one open finding)

**What is wrong** (reported by fish-mfd; these are the shapes, the exact outputs were not kept):

- `get_context {"paths":["core/units.py"]}` listed as "constraints" bare table cells of field names from an
  unrelated spec, each "supported" by an example file whose path says it is an INVALID or FAIL example, at "line 0".
  It omitted the one rule that governs the file (the agent instruction file's "**When converting units:** only
  through `core/units.py`") and the contract README for units. `docs_for_paths` on the same index returns exactly
  the right five documents, that line among them.
- `get_context {"topic":"ingest"}` named the documentation index as a source of truth for ingest and not the
  spec the instruction file links as its design.
- `get_authoritative` with one candidate said "Unsure: 1 documents cover this and none clearly wins", "contested"
  with no other document named, and "mostly because: every document starts here" (the scoring's base term).
- `get_authoritative {"topic":"run log"}` returns documents that only contain the word "run". After the F4 fix it
  answers **confidently** "Trust docs/specs/rebuilds.md: it is the source of truth for this", while the document
  titled "Run log of the first conductor" is not a candidate. A confident wrong answer is worse than "unsure".

**General properties to fix** (not the examples): (P1) a claim that is only a name or a list of names is not a
constraint; (P2) word overlap with an example or test-vector file is not support, and "line 0" is not a location;
(P3) the rules that constrain a path live in the instruction file as "When touching X: do Y" bullets, and Plumb
already extracts them and already knows which documents mention a path, so a capsule must lead with those; (P4) a
constraint shown for an area must be about that area; (P5) a message must agree with the data beside it, and a
topic must match a document's title, headings or path by its distinctive words before a document is called the
one to trust.

**Where to start.** `engines/capsule/`, `indexer/query/capsule.go` and `capsule_corpus.go`,
`service/knowledge/context.go` and `authority.go`, and how `docs_for_paths` is served.

**Partial work, unreviewed.** Branch `fit/f11-context-quality` (worktree
`.claude/worktrees/agent-a6b4e7e7e03dbaf03`, based on an early commit of the fit branch, so it needs a rebase):

- `167d473a` "A condition label makes an instruction": the directive extractor accepts "When X: do Y" without a
  cue word (`markdown/directives`).
- `8a31cc15` "A capsule's constraints are about its area: path rules first, no names, no example support"
  (`indexer/query/capsule_corpus.go`, +213 lines, with `capsule_area_test.go`).
- `c67c51a2` WIP: `service/knowledge/authority.go` and `context_quality_test.go`. The agent was stopped mid-work;
  this commit is not known to build or pass.

It also touched `design/APP_DESIGN.md`, `tests/eval/m5/m5_eval_test.go` and `service/lists/systemfacts.go`; check
why before keeping those. The agent ran 125 tool calls without finishing. If you redo it, split it: one agent for
the capsule (P1 to P4), one for the `get_authoritative` messages and topic matching (P5), each with a budget.

**Fixed looks like:** the capsule for `core/units.py` names the instruction-file rule and the units README and
nothing from the unrelated table; no "supported:" pointing into an example or fixture path; `get_authoritative`
with one candidate says so plainly; a topic that matches nothing by title, heading or path says nothing clearly
covers it. `docs_for_paths` output must not change at all.

### 3.2 "Still reading this repository" never ends

**Evidence.** fish-mfd: `plumb status` said "still reading" for the whole session, with eleven "snapshot published"
lines for one commit and plumbd at over 100% CPU. Reproduced here on **static clones with nothing changing**, on
master and on the branch alike: three clones (etcdadm, telltale, boatctrl) had the default branch republished about
six times each and two of them were still "reading" after 42 minutes. The machine was heavily loaded, so times mean
nothing, but a repository that does not change should reach "up to date" and stay there, and these did not.

**Not investigated.** Start with what schedules a run when nothing changed: `indexer/pipeline/quiet.go` skips only
jobs marked `Periodic`. Candidates: git commands Plumb itself runs touching `.git` and waking the watcher; each
stage (`first_useful`, `documents`, `symbols_rest`) scheduling a follow-up run; the repository state staying
"indexing" while background stages or the AI queue run. This is the perf stream's (`pf-*`); do not fix it inside
an unrelated ticket.

Side effect of F6: `plumb check` now prints "Plumb is still reading this repository" and sets `behind: true`
whenever this is the case, so in fish-mfd every check will carry the warning until this is fixed. That is honest.

### 3.3 Link resolver: host names and platform APIs read as code symbols

`https://fish.local:8443` and `navigator.standalone` in a spec were resolved to the code symbols `Event.local()`
(in a tide-table test) and `StandaloneInput.standalone()`. They then appear as "dependencies that changed" in
freshness. Property: dotted tokens in prose that are host names, URLs or platform APIs, not symbols of this
repository. The resolver (`engines/linkres`, and `markdown/parse/mentions.go`) is owned by ticket ac-06; give it
this property. Changing `pathCandidate` or the mention parser rewrites every parse golden.

### 3.4 Decision watches

- A watch hit has no file path in `plumb check` (the row starts with a blank): the subject is the decision.
- A sentence that cites the very decision it trips is reported ("... including 'Use PostgreSQL as the database'
  (rejected in ADR-0021) ..."). It is not someone re-opening the decision.
- `TestM89TripwiresKeywordWatchReadsCodeSymbols` fails on master.

All in `engines/tripwires` and `indexer/derive/eng_tripwires*.go`. The conductor filed fx-02 for the two earlier
failing watch tests; it has landed and this third test still fails.

### 3.5 Rules that read a document's words are blind to uncommitted documents

`env.Extractor.Bytes(ctx, d.Content, d.Path)` fails for a document that is not committed, because git holds no
object for its content id. I added `docBytes` (`indexer/derive/gone.go`), which falls back to the copy's own file,
and used it in two places only: the "sentence records a removal" rule and the supersession reader. **About twenty
other call sites still read by content id** (`grep -n "Extractor.Bytes(" backend/internal/indexer/derive/*.go`):
claims, ideas, decisions, watches, instruction rules, duplicates, safety. Each is blind to exactly the documents
someone is writing now. Check which matter (the stored links and claims of an uncommitted document do exist; only
steps that re-read the text are affected) and move them to `docBytes`.

### 3.6 Other readers that may see only an overlay's own rows

F2a was "a reader took a checked-out copy's stored difference for its whole tree". I fixed the six readers of
**files**. I did not audit other tables read by snapshot key in derive: `env.Contents.Facts(ctx, env.Key, ...)`
(module roots for systems) and `env.Graph.Edges(ctx, env.Key, ...)`. If facts or edges are also stored as a
difference for an overlay, the same bug exists there. One query on a real index settles it: compare row counts per
snapshot in `facts` and `relationships` for a worktree snapshot against its base.

### 3.7 Known gaps, deliberately left

- **Value conflict misses a restated sentence.** "`fetch_margin_deg` is 2 degrees." against "The setting
  `fetch_margin_deg` is 1 degree." is not detected: "degrees" is not in the closed unit list, and the two sentences
  must read the same apart from the value. Do not fix this with "same code name, one number each": `window`,
  `timeout` and `retries` are row keys in tables about different things in every repository (that was F9).
- **`isAbsolute` treats any "in", "for", "if", "when" in a sentence as a scope** (`markdown/directives/cue.go`), so
  "Never write in place." is never flagged. Narrowing it changes stored directives for every consumer.
- **F1:** an option whose name has no distinctive word is reached only by overall similarity. A rejected option of
  a superseded decision is shown with the option's outcome, not the decision's status.
- **F3:** no stemming ("converted" does not match "conversion"); two real duplicates that both carry a generic
  title ("Overview") are only listed unless the intended path is in the same folder.
- **Session notes are exempt from "not linked"** on purpose. A tool-written handoff (`handoffs/x.md`) is exempt only
  once a model has typed the document as a handoff; with no model it is reported. See section 6.
- **The parser's supersession words** (`markdown/parse/mentions.go` `supersedesWords`) lack "superced" (the
  spelling adr-tools writes) and "has moved to". Adding them changes parse goldens.
- **The deletion date is the commit's UTC date**; the commit id is now printed beside it.
- **CLI commands other than check do not print the "another copy" line**; only MCP answers do.
- **`docs_for_paths` for a path that no longer exists** answers "no documentation" although documents name it.
- **The disk check runs `git check-ignore` once per unresolved path** (remembered within a run). Fine for hundreds;
  for a repository with thousands of unresolved mentions, batch with `git check-ignore --stdin`
  (`indexer/diskfacts`).

## 4. For the owner to decide

1. **`check_prior_decisions` and decisions in force.** Twice an agent proposed something an accepted decision
   forbids and got "none found". The spec (`design/APP_DESIGN.md` §10.10) limits candidates to rejected, deferred,
   superseded and reverted. Reporting accepted decisions needs a spec change, wording that is not "turned down
   before", probably a protocol addition, and a precision rule.
2. **What counts as "reviewed" for agent-written rules.** In a repository where the owner works only through
   agents, every commit is agent-made under his git identity, so "nobody has reviewed" cannot be known from git and
   the card can never close. An acknowledgement in the app?
3. **A branch's own edits as "says something different from the default branch".** The spec's own example makes
   this a finding. The fish-mfd session's argument: inside the worktree that is making the change, differing from
   master is the intended state, so the finding is useful to a reviewer of the merge and noise to the agent doing
   the work.
4. **Freshness counts linked documents in either direction** (spec §10.6, `P_related`, at most 10 points). A note
   that links to a spec and then changes counts against the spec. The arrow looks the wrong way round.
5. **Partial supersession has nowhere to live.** "Changed in part by [ADR-0059]: ... holds for synthetic runs
   only" is correctly not read as superseded, but an agent reading the older record is not pointed at the newer
   one. Wanted: keep it current and carry a pointer with the sentence's own words.
6. **The owner's idea, not written up:** a setting at first run and per repository for no AI, on-device AI or
   another AI, with a small "mapping" pass that sorts documents into kinds. This work held every fix to "correct
   with AI off", so that setting can sit on top. He was told a short idea doc would be written if he asked.

## 5. Installing

A new install is the owner's step. What changes for running agents:

- **`plumb check` means something different.** It reports on the copy it is run in, uncommitted edits included,
  not the default branch. Counts will differ from before. In a worktree it lists that worktree's own findings.
- One full re-derive of every repository, because of the engine version bumps in section 2.
- The session briefing can begin with one of two notices (Plumb not running; written for another copy).
- MCP answers about another copy begin with one plain line saying so.

**Check after install, because only unit tests cover them:** (1) quit Plumb, start an agent session in a
registered repository, and see the briefing begin "Plumb is not running, so its tools will not answer ..."; (2)
create a new worktree inside a repository folder and start a session in it before Plumb has read it: the briefing
should begin "Plumb has not read this copy (...) yet".

The fish-mfd session will also want to run its batch on the real checkout. Its real repository has no remote, so
its default branch is local master; that is why the "one commit ahead of the remote" bug could only be seen on a
clone.

## 6. A pattern worth knowing

Three of the eleven findings had one root: **a table cell of names is treated as a statement with one identity.**
A claim's key is its words with the values masked, and identifiers are masked, so every row of a table of names
has the same key (F9, F9b, and the capsule's "constraints" in F11). Anything that pairs claims by key across
documents or across copies will pair unrelated rows. Look for this before fixing a fourth symptom of it.

A second root appeared twice: **a rule that depends on a model's answer has no rule-only floor.** The "not linked"
exemption for handoffs needs a model to have typed the document. With no model it is wrong. Every finding should
be right with AI off and sharper with it on.

## 7. Other sessions and tickets

- **fish-mfd-ab** (the application's session): paused on the owner's word about tokens. It verified batch 1
  (F2, F4 to F10) on build d8103a3a of the branch and saw F1 and F3 pass once. It asked for nothing in return. It
  made three document fixes of its own in fish-mfd (a stale sentence, missing index links, a pointer from ADR-0031
  to ADR-0059). The owner quit Plumb himself at 12:26 on 2026-11-29, so there is no crash to look for.
- **markdown-doc-app-71** (the swarm conductor). It holds tickets for this work: **cancel fp-28a and fp-15**, both
  fixed here (fp-28a is F4; fp-15 is the "another copy" line). It also held fp-52d, pf-07 and df-02 because they
  touch files this work changed; they can be released now that it has landed. df-02 rewrites the three
  "make dogfood-up" messages in `mcp/bridge.go` and `service/knowledge/target.go`, which this work left alone.

## 8. How to check your work cheaply

Never test against `/Applications/Plumb.app` or its data folder, and never write to `/Users/davidmann/www/fish-mfd`.

```
S=<your scratch folder>/fit ; mkdir -p "$S/s" && chmod 700 "$S/s"
git clone -q /Users/davidmann/www/fish-mfd "$S/repo"          # or a small repository of your own
(cd backend && go build -o "$S/plumbd" ./cmd/plumbd && go build -o "$S/plumb" ./cmd/plumb)
# start the daemon in the background (swairm run --bg --name <n> -- <script that cds to $S and runs:)
./plumbd -mode standalone -data "$S/data" -repo "$S/repo" -socket s/p.sock -log-file "$S/plumbd.log"
```

- A Unix socket path is limited to about 100 bytes. A scratch path is longer, so give `-socket` a short relative
  path, and to call the CLI from another folder make a short symbolic link to `$S` and use it for `--socket`.
- A clone lacks what is only on the owner's disk. For F7 I copied one untracked file and its
  `.git/info/exclude` line into the clone; for worktree cases I added one with `git worktree add`.
- `plumb check` now reports on the folder it is run in, so `cd` into the copy first.
- To call an MCP tool without an agent: start `plumb mcp --socket <sock> --tools all` in the copy's folder and send
  three JSON-RPC lines on its standard input: `initialize` (protocolVersion "2025-06-18"), the
  `notifications/initialized` notification, then `tools/call` with `{"name": <tool>, "arguments": {...}}`.
- Indexing a 2000-file repository took 4 to 10 minutes on a loaded machine. **Do not run several daemons at
  once**: three at once took the machine to a load of 59.
- Prove each new test fails without the fix. Do not use `git checkout -- <file>` to undo a temporary edit when the
  file also holds uncommitted work; I lost a change that way. Commit first.

## 9. What went wrong with tokens, so you do not repeat it

- One main session on the most expensive model did most of the work, with several hundred tool calls. Every call
  re-reads the whole conversation.
- The token optimizer warned three times to compact; the session carried on.
- About eight rebuild-and-re-index cycles, one per small fix, each followed by waits that were themselves turns.
- Two Opus agents ran over 100 tool calls each with no budget; one never finished.
- Long messages in both directions with the partner session.

Do instead: plan once; one Sonnet agent per fix with a tight brief, a tool-call budget and "commit, write what
remains, stop"; Opus only where the design is hard; review and merge in the main session; one rebuild per batch;
start long background work and end the turn; tell the owner what a round will cost before starting it.
