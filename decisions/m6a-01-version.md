# m6a-01: info.version stays 1.0.0 until the conformance goldens can be updated

**Context.** The card asks to bump info.version to 1.1.0 (plumb.v1.1) and to keep the existing conformance goldens byte-identical. 17 goldens in backend/tests/conformance/testdata/ contain `"protocol":"plumb.v1.0"` from `gen.ProtocolVersion`, so the two conflict. The lead chose option B (add the testdata to this task's scope and apply the mechanical replacement plumb.v1.0 → plumb.v1.1), but this session's permission system refused the edit of the golden files, and an agent message is not a human approval.

**Decision.** The catalogue keeps `info.version` 1.0.0 (`ProtocolVersion` "plumb.v1.0"); all new ops and topics are in it. The goldens are untouched and green.

**Why.** Editing golden expectations needs a human's go-ahead in this environment; a failing gate is not an option.

**To finish the bump** (a human or a session allowed to edit goldens): set `"version": "1.1.0"` in protocol/plumb.v1/openrpc.json, change `"version": "1.0.0"` to `"1.1.0"` in the "bad version" case of backend/cmd/plumb-protogen/main_test.go, run `go generate ./...` in backend, replace `"protocol":"plumb.v1.0"` with `"protocol":"plumb.v1.1"` in backend/tests/conformance/testdata/*.jsonl (17 files, nothing else), then `make test-backend lint-backend`.

**Revisit when** the bump is applied; then delete this note's open item from the handoff.
