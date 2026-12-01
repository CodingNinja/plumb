# m5-11: claim evidence bounds, tiers and what is not decided

Context: APP_DESIGN §10.9 evidence linking and states; RepoSource has no `git grep` (S27).

Decision:
- Literal search reads the bytes of the document's DIRECT dependency files (graph edges of tier direct to a file) through Env.Extractor.Bytes and uses bytes.Index (claimev.FindLiteral). Bounds: at most 40 files per document (MaxLiteralFiles, direct deps sorted by path), at most 2 MiB per file, first hit per (literal, file), at most 50 evidence rows per claim, at most 3 symbols and 3 tests per identifier, symbol lookups read one page of 200 per name. Subsystem files (structural tier) join when m5-16 writes subsystems; the LiteralHit.Structural flag and tier mapping exist, nothing feeds them yet.
- Evidence kinds: identifier -> symbol_match (direct; 0.95 unique, 0.7 ambiguous); path -> path_mention (direct); tests found by conventional names (test<Name>, Test<Name>, <name>Test(s)) -> test (structural); versions/commands -> fact (direct, supports or contradicts; a version contradicts only when the claim text names the fact's tool family).
- States: contradicted (contradicting evidence, or a lockfile dependency gone: file or symbol missing, literal absent, fact value differs) > drifted (a dependency changed) > verified (judged) > supported > unevidenced. Verification = newest human, judged, unsuperseded verification, claim-level or whole-document; section-level ones are ignored.
- Not decided: drift against the document's LAST CHANGE when no verification exists (needs per-file last-change times); left out for v1 lean, state stays supported.
- claimstates (L2) declares no claim_evidence columns (L1 columns, an L2 engine may not write them); its verification rows are evidence.* rows of rule claims.verification@1.
- L2 verification evidence rows are written only for claims with a verification; a verification that disappears leaves stale L2 rows until the claim set is replaced.

Revisit if: the claims engine (m5-07) changes the token kinds; M5 subsystems exist (add structural files); drift vs last change is wanted.
