# m1-09: filler docs capped at 3 inbound Related links

## Context
The acceptance spot-check (APP_DESIGN §15.4 and BUILD_PROMPT §6 M1) says `docs/architecture-final-v2.md` has the most
inbound links. The architectureFamily plant gives it 7 (README plus six guides). The telltale fill picked its
"Related" links uniformly among earlier pages, so some filler pages reached 9 inbound links and beat the winner.
No nondeterminism was involved: the fixture itself contradicted the expectation.

## Decision
`TelltaleBase.pickRelated` skips pages that already have 3 inbound Related links (`relatedInboundCap`). The check in
`Tests/EntropyCoreTests/Acceptance` counts inbound links over all docs except the hub `docs/index.md` (which every
page links back to by design) and requires the winner to be the unique maximum and to equal the expectation's 7.

## Why
Fixing the generator keeps the plant honest; changing the expectation or the winner's links would hide the defect.

## Revisit if
A later scenario links the winner less, or plants a more-linked doc on purpose.
