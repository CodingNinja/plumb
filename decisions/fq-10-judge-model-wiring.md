# fq-10: the running app gives the judge a model (keyword decision watches first)

Status: accepted (2026-11-29)

## Step 1: what the running daemon judges today (before this ticket, master 34cfe502)

Nothing is judged by a model. Line numbers are as of 34cfe502.

1. **Nobody hands a model to the judge.** The only `judge.Stage` in production code is
   `backend/internal/indexer/derive/eng_briefing.go:326`:
   `judge.Stage{Store: judge.NewMemStore(), Key: briefing.MeasuredKey()}`. `OnDevice` and `Strong` are nil, so
   `Stage.pick` (`backend/internal/intelligence/judge/stage.go:141`) answers `judged.WaitNoModel` for every
   candidate. Nothing in production implements `judge.Model` or `tripwires.Judge` (grep: only tests).
2. **Which candidates pass on measured precision alone: none.** The measured key built into plumbd
   (`backend/internal/engines/briefing/answerkey.json`, read by `briefing.MeasuredKey`) has no rule at 90% precision
   over at least 10 labelled findings (best: `integrity.missing_reference` 1 of 10; `decision.tripwire_hit` 0 of 118).
   So `judged.TrustedRule` is false for every rule and every candidate is `judged.Waiting`.
3. **Which wait, and where it shows.** All of them wait, and only for the agent Briefing:
   `judgedFindings` (`eng_briefing.go:192`, `:331`) returns `rep.Briefing()`, which keeps Confirmed and Unchecked
   items, so the Briefing's findings list is empty on every repository. `Report.Status()` / `judged.WaitingSentence`
   (the plain "N possible problems are waiting to be checked" sentence) is called by no production code, so nothing
   says they wait. The verdicts live in a memory store that dies with the derive pass.
   The app's findings list is not filtered by the judge at all: every other rule's candidates show there as plain
   findings, unchecked and unlabelled.
4. **Which are dropped: every keyword decision-watch hit.** The registered tripwires engine has no judge
   (`eng_tripwires.go:21`, `Register(tripwiresEngine{})`), and `tripwires.Judged` drops a keyword hit when the
   judge is nil (`backend/internal/engines/tripwires/judge.go:50`). Since fq-05 (c0e9fdf6) and fx-02 (4dd26800)
   the running app shows no keyword-watch finding and says nothing about it. Package, import and path hits need no
   judge and still show.

### Where the on-device model lives, and how derive can reach it

- The model is not in plumbd. The Mac app's Foundation Models worker connects over plumb.v1 and registers with the
  daemon's AI router (`backend/internal/daemon/ai.go:35`, `intelligence.NewRouter`). Work reaches it only as router
  jobs: `Router.Enqueue` answers from the result cache (`cache.sqlite`) at once, or queues the job and offers it to
  a worker the repository's AI policy allows (on-device only in v1, `intelligence.DefaultPolicy`).
- The router's catalogue already has the task a keyword watch needs: `contradiction.check`
  (`backend/internal/intelligence/task.go:193`): two sides "a" and "b", answer contradict / compatible /
  different scope or time / unclear, an exact deciding quote, the cited evidence. The Mac worker runs it
  (`clients/apple/.../PlumbIntelligence/Tasks/TaskRunner.swift:128`). The Replay provider
  (`intelligence/providers.go`) answers it from recordings, which is how the test stands in for the Mac.
- Derive engines are pure and have no model. The router is asynchronous, so a derive pass must never wait for a
  model: it asks, takes a cached answer when there is one, and otherwise queues the question and reports the
  candidate as waiting. The answer is used by the next pass over that repository.
- The briefing judge (`judge.Stage`, design point 3) has no task in the router's catalogue: its question ("real /
  not real / not sure, why, both quotes, fix, severity", `judge.Instructions`) is new, so wiring it needs a new
  catalogue task, its Swift Generable schema and worker case, and replay recordings. That is more than this ticket.

## What this ticket changes (the tripwires part)

- `judge.Contradictions` (`backend/internal/intelligence/judge/contradictions.go`) is the real `tripwires.Judge`: for
  a keyword hit it asks the router's `contradiction.check` with the decision's own sentences as side "a" and the
  changed text as side "b". A cached "contradict" whose cited evidence is a decision sentence makes the hit a
  finding, quoting that sentence and the model's why; compatible, different scope or time, and unclear drop it.
  With no answer yet (queued, AI off, no worker, not ready, or the model's answer was refused) the hit **waits**.
  Verdicts are kept where every other AI answer is kept: the router's durable result cache, keyed by the content of
  the question, so an unchanged hit is never asked twice and an answer outlives a restart and an index rebuild.
- `tripwires.Judged` keeps a waiting hit (`Hit.Waiting` with the reason) instead of dropping it, and
  `tripwires.Candidates` turns a decision's waiting hits into **one** finding per decision that says, in plain
  words, that possible conflicts are waiting to be checked, why they wait, and what to do (turn AI checking on, open
  the Plumb app, or wait for Apple Intelligence). It is severity info, it never says the change goes against the
  decision, and it closes by itself once every hit is answered. A keyword hit is never shown as confirmed unless a
  model said "contradict".
- `derive.CatalogueWith` swaps an engine of the registered catalogue by name, so the daemon's wiring is one line.
  **Not wired into the daemon here** (conductor, Q23: `daemon/runtime_repo.go` belongs to pf-03; follow-up fq-12):
  in `RepoRuntime`'s `pipeline.New(pipeline.Deps{...})` add
  `Catalogue: derive.CatalogueWith(derive.NewTripwiresEngine(judge.Contradictions{Router: rt.d.AIRouter(), RepoID: rt.id.String()}))`.
  `AIRouter()` is nil when AI is off at launch: every keyword hit then waits with "AI checking is turned off".
  Until fq-12 lands the running app keeps fx-02's behaviour (no judge, keyword hits dropped, nothing shown).
- The tripwires engine version goes from 6 to 7, so every repository re-derives its watch findings once.
- Hosted stays off: the router's v1 policy is on-device only, and nothing here can send text anywhere else.
- Test (a2, a3): `TestJudgeModelWired` (`backend/internal/indexer/derive/eng_tripwires_judge_model_test.go`) runs the
  pipeline with `CatalogueWith` and the router, the Replay provider standing in for the Mac's model: before an
  answer, one info finding says the two hits wait and what to do; after it, the contradicting change is a finding
  quoting the decision's sentence and the other is dropped.

Learned on the way: a candidate without a fix prompt makes the findings engine fail, and the runner isolates it
silently (no findings at all for the snapshot). A model answer the validator refuses is stored as skipped and asked
again on the next pass.

## Follow-up tickets (not done here)

0. **fq-12** (filed by the conductor): the one-line daemon wiring above.
1. **Briefing judge on the on-device model**: a `finding.judge` catalogue task (prompt = `judge.Instructions`,
   output = `judge.Answer`), its Swift schema and worker case, replay recordings, a `judge.Model` over the router
   (the same ask-or-wait shape as `Contradictions`), and `eng_briefing.go` using it; then `judge.MemStore` can go,
   since the router cache is the durable store (or `judge.FileStore` under the data folder if the design keeps a
   separate verdict store).
2. **Say what waits, on screen**: the Briefing and the findings list show `judged.WaitingSentence` (count, reason,
   next step) instead of an empty list; the findings list labels unchecked findings ("Not double-checked yet").
3. **Re-check when an answer arrives**: today the answer is used by the next derive pass, but the quiet periodic
   check (`indexer/pipeline/quiet.go`) skips a pass when no file changed, so a waiting finding can wait until the
   next edit. A completed judge job for a repository should queue a (non-periodic) run of that repository.
4. The answer key (`answerkey.json`) still has `decision.tripwire_hit` at 0 of 118 from before fq-05's rule; it
   should be measured again now that a keyword hit needs a contradiction.
