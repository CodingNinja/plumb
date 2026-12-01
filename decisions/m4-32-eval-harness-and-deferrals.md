# m4-32: eval harness changes, prose symbol mentions, M5 deferrals

PO approval: typed by the PO to the lead in chat, 2026-11-26 ("Yes, all three"), relayed to m4-32.

## Context
TestM4Eval scores engine findings against the planted expectations. Three scoring rules were wrong for the fixtures,
two planted expectations need M5 inputs, and two planted `missing_reference` findings need prose `name()` calls to be
extracted as symbol mentions.

## Decisions
1. Harness (backend/tests/eval/harness): (a) a rule the profile plants no expectation for is listed as "unplanted"
   and not counted as a false positive (edge orphans); the edge "zero false High" negative still applies. (b) A finding
   matched to a planted expectation never violates a path-level negative on the same path (sparseCheckout docs/guide.md:8).
   (c) A fix prompt's byte range passes when it contains the needle at the expected original offset (encodings).
   Also: Pass() was changed (it required Recall >= MinRecall 0.90 on master, and master's score_test asserted two
   misses fail) to the 0.80 warning floor WarnRecall: 0.80-0.90 passes with a WARN, below 0.80 fails. This is a gate
   change licensed by BUILD_PROMPT M4 acceptance (PO 2026-11-26); the harness test asserts both sides of the band.
   Precision still fails below 0.95.
5. Unplanted rules: findings of a rule the profile plants no expectation for are listed, not counted as false
   positives, only for the rules named in Rules.AllowUnplanted (edge: orphan.no_inbound@1 and orphan.unreachable@1,
   the approved edge-orphan case). Every other unplanted finding is a false positive.
2. M3b (granted files markdown/parse/links.go and links*_test.go): prose `name()` is a symbol_mention when the name is
   identifier-shaped and code-looking (underscore, "."/"::" joint, or a capital after the first letter); never in
   headings or link text; positives and guards are in TestProseSymbolMentions.
3. Deferred to M5 (harness.Deferred rows with reasons in tests/eval/m4/m4_eval_test.go): authority.competing_descriptions
   SETUP.md vs README.md (needs a shared-fact cluster) and staleness.freshness@3 CLAUDE.md:13 (needs '/spec'
   directory mention extraction and command-to-manifest-fact dependencies).

## Revisit if
M5 lands claim clusters or mention extraction: remove the two deferred rows.
