# m4-16: tiers, confidences and roots of the references engine (links@1)

## Context
links@1 turns link_resolutions into relationships. Freshness and impact weigh the tiers (direct 1.0, structural 0.5,
§10.6), so the rule has to be exact and recorded.

## Decision
Only statuses `ok` and `ok_not_checked_out` give an edge; every other status (missing, ambiguous, case mismatch,
missing anchor, outside, ignored, external, missing symbol or command) gives none (integrity reports them). url and
command mentions give none (a resolved command names no fact in link_resolutions). A link to the document itself
gives none. One edge per (source, type, destination); when several links name the same target the strongest tier
wins, then explicit link over path mention over symbol mention, then the earliest line.

| Source | Edge | Tier (confidence) | Evidence kind, `detail.match` |
| --- | --- | --- | --- |
| explicit link (inline, reference, autolink, image, wikilink, html, import) to a document or file | doc -> doc / file REFERENCES | direct (1.0) | link, explicit |
| the same, to a directory | doc -> file REFERENCES (node id = the directory path) | structural (0.5) | link, directory |
| path mention whose written path, without leading `./` or `/`, equals the target's full path | doc -> doc / file REFERENCES | direct (1.0) | path_mention, exact |
| path mention matched only by the end of the path (suffix on a component boundary) | same | structural (0.5) | path_mention, suffix |
| path mention naming a directory | same | structural (0.5) | path_mention, directory |
| symbol mention that one symbol answers to | doc -> symbol MENTIONS | direct (1.0) | symbol_match, exact |
| symbol mention that several symbols answer to (the resolution kept the first) | doc -> symbol MENTIONS | structural (0.5) | symbol_match, ambiguous |

A directory is a target file path that is neither a document nor in the snapshot's effective files.

Evidence: path and content of the document holding the link, the link's line, the written text (at most 300
characters) and `{"match": ...}`.

Roots R (exported `Roots`): README* at most 2 directories deep (README.md = 0, docs/README.md = 1, a/b/README.md = 2),
docs/index.(md|markdown|mdx) and docs/README*, SUMMARY.md at any depth, nav entries, agent instruction files (intent
`agent_instructions` or the agent-instructions adapter), and every document under an ADR directory (docs/adr,
docs/decisions, architecture/decisions, adr, also below another directory) that a README root links to, directly or
by naming the directory. Matching ignores ASCII case.

## Why
"Depth <= 2" read as directories keeps package READMEs in a monorepo from being orphans; reading it as path
components would drop a/b/README.md. The tier split follows the task card; the 1.0/0.5 confidences are the weights the
freshness plan names. Ambiguous symbols are structural because the edge may point at the wrong symbol.

## Revisit if
Freshness or impact needs ok_not_checked_out targets weighed differently, or the resolutions start storing which
fact or config key a mention matched (then add doc -> config_key / fact edges).
