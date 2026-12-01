# fp-47b: mask keys where text leaves Plumb for an agent

## Done
- `backend/internal/mcp/mask.go`: `maskResult` masks every string of an op result with the §13.4 scanner
  (placeholder `⟦REDACTED:<rule>#n⟧`, numbered per result). Called once at the top of `Bridge.result`
  (bridge.go, one line, conductor Q26), so both `structuredContent` and the rendered text of every tool
  (get_document, search snippets, get_context and the rest) are masked. The renderers in render.go read the
  already-masked result, so render.go needed no call of its own (masking twice would be "mask once" broken).
  A result with no secret is passed through byte for byte.
- `backend/internal/indexer/query/capsule.go`: `MaskCapsuleInputs` masks the text of a capsule's inputs before
  `capsule.Build`, so the Markdown, JSON and hash are all over masked text. Called in `Service.Capsule` and in
  `CapsuleOver` (stores.go, one line, conductor Q26; this is the path MCP get_context uses).
- `backend/internal/indexer/query/refusal.go`: the pasted refusal text is masked before it is parsed (Analyse and
  AnalyseStores), and the quoted claims, refutations and proposed fix are masked after the lookups (`maskQuoted`).
- Tests: `mcp/mask_test.go`, `query/mask_test.go` (each checked to fail with the masking removed).

## Not done
- Capsules stored by the derive engine (`indexer/derive/eng_capsule.go`) and built for the app's Systems page
  (`service/lists/systems_page.go`) are not masked: they are shown on the Mac, not sent to an agent, and those
  files were outside this ticket. Anything they hand to an agent through MCP is still masked by the bridge.
