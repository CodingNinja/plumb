# m4-06: EngineRunner choices

Context: card m4-06 and §8.6 S6/S7, §10.0, §15.3 #1, #8, #15; PO lean rules 2026-11-26.

Decisions:
- **Refusal:** New always returns a Runner; when engine.Validate (against engine.InputColumns) refuses the catalogue, or Deps.Clock is nil, New logs the error and returns it, and every Run returns the same error without running anything. There is no debug-only path: the pipeline publishes only after a nil Run error.
- **Zero values are invalid:** Mode (Full, Dirty) and Layers (OnlyL1, OnlyL2, Both) start at 1, so a forgotten field fails with ErrInput instead of silently running a full pass. An L2 pass needs Input.Ledger; Dirty needs Input.Batch.
- **L2 inputs:** BeginL2(key, as_of, Ledger.Hash()) once per L2 pass, before the first L2 engine; every L2 engine gets the same L2Env (as_of, ledger_hash, the full Snapshot, ReattachTies). meta.ledger_hash is the hash of the snapshot as given; engines that must read human rows only call Ledger.Human() themselves (attention needs companion rows). The runner adds no ledgerview.AsOf call (PO audit A5).
- **Commit before the next engine:** engines run one at a time; every store Update returns after its units are applied, so the next engine reads committed rows. The runner adds no transaction of its own.
- **Candidates:** held in memory for one pass. Each engine's sink accepts a candidate only for a rule in its Spec.Rules that it also writes as candidates.<rule>, and All() returns only the candidates of the candidates.<rule> columns its Spec reads.
- **Evidence hook (#8):** with CheckEvidence, Findings.WithoutEvidence(key) after every engine of both passes; non-zero fails the run with ErrEvidence naming the engine.
- **Cancellation:** checked before each engine and before BeginL2; an engine's own store units stop between units. Writes are idempotent replaces and the generation is not bumped, so a re-run repairs a stopped run (tested against an uninterrupted run).
- **Report rows:** the rows each engine hands to the Graph, Scores and Findings stores in successful Updates, plus its emitted candidates; counted by thin wrappers on the Env stores (each iterator counts its longest read, so a store that reads twice is not double-counted). Writes through Env.Files/IndexDB record stores are not counted. Durations come from Deps.Clock only.
- **Not built (lean):** no rule catalogue (NewRuleSet) in the runner (the findings engine owns NewFinding's RuleSet); no filling of L1Context.RuleVersions from the specs (the pipeline sets the base Env); no Default/overlay full-vs-incremental policy (§10.2: the pipeline chooses Mode per snapshot).

Revisit if: the Index Inspector needs per-store row counts, or an engine writes through its own record store and its rows must be reported.
