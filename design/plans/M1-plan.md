# M1 plan: notes and acceptance

Entropy generator

Kept from the milestone's plan file when the tickets moved into swairm on 2026-11-29. The tickets are no longer in this repository: `swairm ticket list --milestone M1 --all` lists them. The text below is the plan's own, unchanged, so it may name commands and files of the old agent kit.

## Notes

1. All line numbers refer to design/APP_DESIGN.md at tag m0. Read cited ranges with Read offset/limit; never the whole spec (design/steward/lessons.md rule 1).
2. Source layout contract (set by m1-01, used by every scope glob): tools/Entropy/Package.swift; Sources/entropy/main.swift (CLI only); Sources/EntropyCore/Core/* (m1-01); Sources/EntropyCore/Telltale/* (m1-02); Sources/EntropyCore/Scenarios/Docs/* (m1-03); Scenarios/Agents/* (m1-04); Scenarios/History/* (m1-05); Scenarios/Golden/* (m1-06); Sources/EntropyCore/Profiles/{Refusals,Injection,Secrets}/* (m1-07); Sources/EntropyCore/Profiles/Edge/* (m1-08); tests mirror it under Tests/EntropyCoreTests/<Area>/. The kit's scope globs are bash case patterns, so dir/* covers subfolders.
3. m1-01 lands a stub function for EVERY scenario name, already registered in its owning area file, so no later task edits the registry or Core/*. If a task needs a Core change, it records it under Needs in its handoff and uses tools/agents/ask. It does not edit outside its scope.
4. Output layout contract: <out>/expectations.json, <out>/ledger-seed/<scenario>.json, <out>/transcripts/*.jsonl, <out>/refusals/*.txt, repos as sibling folders (small: <out>/telltale, <out>/telltale-wt-can, <out>/telltale-shallow, <out>/telltale-rewritten; edge: one folder per edge case). Nothing under <out> may contain the absolute <out> path, except git's own worktree/remote bookkeeping, which the hash excludes.
5. Out of M1 scope: profiles large, agentSprawl, adrHeavy, polyglot and the largeProfile scenario (§15.4 line 5739). The CLI accepts those names and exits 2 with 'profile not in generator_version 3'.
6. Gate: task-land runs LAND_GATE (default make test). m1-01 adds make test-entropy. M1 touches no app code, so the lead may set LAND_GATE='make test-entropy' for m1-02..m1-08 and keep the full make test for m1-01 and m1-09.
7. Parallelism: up to 3 of m1-02..m1-08 at once. Their scopes are disjoint, and all of them depend only on m1-01.
