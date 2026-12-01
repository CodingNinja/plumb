# m4-03: fingerprint and evidence-hash byte layouts (permanent)

Context: §9.1.1 says `fingerprint = sha256(rule_id + subject_key + evidence_key)` and that a finding's triage state reopens when `evidence_hash` changes. ledger.finding_states (and suppressions, alignment marks) join on both values, so their byte layouts can never change without a ledger migration. The plan asks for 0x1F separators and json/v2 Deterministic over sorted evidence.

Decision:
- **Fingerprint** = lower-case hex sha256 of the UTF-8 bytes `rule.Name() 0x1F subject_key 0x1F evidence_key`. The rule enters by **name without @version**, so bumping a rule's version (an engine fix) keeps every finding's triage state; findings.rule_version still records the version. Candidate.Validate refuses keys containing 0x1F, so the split is unambiguous. An empty evidence_key is allowed (subject-only rules such as orphan.no_inbound).
- **EvidenceHash** = lower-case hex sha256 of a compact JSON array whose elements are the evidence rows, each encoded with json/v2 `Deterministic(true)` as the object `{"kind","path","content_oid","commit_oid","symbol_key","start_line","end_line","excerpt","detail"}` in that order, every member present (empty string, 0, or `null` detail); `detail` is in RFC 8785 canonical form (jsontext.Value.Canonicalize). The element encodings are sorted bytewise before joining, so the hash is independent of evidence order and of key order inside detail. Invalid UTF-8 or invalid detail JSON is an error (never silently replaced, which could make two different inputs collide). An empty list hashes `[]` (NewFinding never gets there: it refuses a candidate without evidence).
- Every evidence field is hashed. Engines decide sensitivity by what they put in Evidence: a locator that should not reopen a dismissed finding (for example a line number that moves when unrelated text is inserted above) belongs in the Subject, not the Evidence.
- Two vectors of each are pinned in hash_test.go, computed independently with Python hashlib.

Why: name-only fingerprints follow how code-scanning tools key issues (the rule key, not the rule version), so triage survives engine releases. Sorting encodings is the simplest order-independent canonical form; JCS for free-form detail is the standard.

Revisit if: a rule's meaning changes so much that old triage must not carry over (rename the rule instead of bumping its version), or the ledger gains a fingerprint-version column.
