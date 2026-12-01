# m3b-07: burst grouping rule

## Context
§10.2: at least 3 knowledge documents created within 30 minutes on one branch with the same agent kind form a burst
(`doc_bursts`). The fixture `entropy-small` agentBurst creates 5 documents in about 10 minutes.

## Decision
`attribution.Bursts([]Created{doc, branch, agent kind, created Unix seconds}) []Burst`:
1. Documents with an empty agent kind never join a burst.
2. Group by (branch, agent kind); sort each group by (created time, uid string).
3. Walk the group: the first unassigned document is the anchor at time t. The window is [t, t + 1800 s], inclusive
   (a document exactly 30 minutes after the anchor is inside). If the window holds >= 3 documents they form one
   burst (started = anchor time, ended = last member time) and the walk resumes after the last member. Otherwise the
   anchor joins no burst and the next document becomes the anchor.
4. Output is sorted by (started, branch, agent kind). Input order never matters.

## Why
A left-anchored greedy window is deterministic, gives each document to at most one burst, and makes every member lie
inside one 30-minute window (the §10.2 wording). Inclusive boundary: "within 30 minutes" includes exactly 30.

## Revisit if
A real repository shows long chains (a document every 20 minutes) being cut into several bursts where one is wanted;
a chained (gap-based) rule would then replace the window.
