# m0b-05: where generated code lives and how drift is caught

**Context.** The task scopes Go to core/internal/protocol/gen, Swift to PlumbClient's Generated/ folder and TypeScript to web/generated. lint-core's staleness hash only covers core/.

**Decision.**
- `core/internal/protocol/gen/generate.go` holds the only `//go:generate` (`go run plumb.app/core/cmd/plumb-protogen -root ../../../..`). It writes gen/{types,ops,mcp}.go and gen/mcp_tools.json, Generated/PlumbV1{Types,Client,Constants}.swift and web/generated/plumb.v1.ts. Go files carry the standard `// Code generated … DO NOT EDIT.` line (golangci-lint skips them); the others carry "Do not edit".
- `gen/runtime.go` is hand-written: ValidationError, ErrInvalidParams, ErrUnknownVariant, the path helpers, `(*RPCError).Error` and NewApplicationError. Keeping them out of the generator keeps its templates small and lets the linter see them.
- `TestCommittedOutputsAreCurrent` (core/cmd/plumb-protogen) is the golden test: it regenerates in memory and compares every output, and fails on stray files in the Swift and TS output folders. It also covers the files outside core/.
- `plumb-protogen -check` reports stale files without writing. Writes go through os.Root under the given root, with a `//plumblint:ignore repowrite` waiver (the generator writes the source tree, not a user repository).
- The Go op table is transport-free (seam 16): `Handlers[P]` has one method per client request taking `(ctx, principal P, *Params)`; `Bind` returns method → `Handler[P]`, where the transport passes a `decode func(any) error`, so no codec type appears in the table. Params are validated before the handler runs.
- The Swift client is `PlumbV1Client` over a `PlumbTransport` protocol (request/notify); `PlumbServerNotification.decode(method:params:using:)` decodes server notifications. m0b-07 implements PlumbTransport and owns Package.swift.

**Why.** It is what the scope and the m0b-01 staleness check allow, without editing the Makefile.

**Revisit if** lint-core's hash is widened to cover Packages/ and web/ (the golden test can then stay as a faster local check).
