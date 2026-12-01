# m8a-05: MCP SDK pin, bridge choices

## Decision
- `github.com/modelcontextprotocol/go-sdk` **v1.8.0** (the newest release in the module cache and on the proxy at
  build time; its `CallToolResult` has `structuredContent` and `Tool` has `outputSchema`). Used low level
  (`Server.AddTool`, `IOTransport`) because the tools are generated from `mcp_tools.json`, not Go types, and the
  low-level path does not re-validate input or output against the schemas. `github.com/spf13/cobra` v1.10.2 is now a
  direct dependency (`plumb`: `mcp`, `version`). The SDK pulls jsonschema-go, oauth2, segmentio/encoding, x/time and
  uritemplate as indirect modules (go.mod/go.sum).
- **Profiles as data.** `core` = the 13 tools of §12.2.1/§12.2.2 plus `list_decision_docs` (m8a-01's document
  listing); `all` = every tool in `mcp_tools.json`. Listed = profile tools whose op is in the welcome `ops[]`. Plumbd
  down at start: the whole profile list, every call answers isError with the dogfood message.
- **Agent principal.** hello `client.name = gen.MCPBridgeClientName`; the local door answers with the agent principal
  (m8a-01). One session; a dropped connection is redialled on the next call (one retry within a call).
- **repo_path.** Given by the caller: kept (resolution `repo_path`). Else `--repo <path>` (`arg`), else the working
  directory (`cwd`), re-read on every call. Only tools whose inputSchema has `repo_path` get it. `index.resolution` in
  the result is overwritten with the bridge's value. MCP `roots/list` (§12.2 step 2) is not used yet: plumbd resolves
  the repository, and the card's order is argument, `--repo`, cwd.
- **Result.** `structuredContent` = the op result without `_meta`; `ResultMeta` goes to `CallToolResult._meta`
  (m8a-01 gotcha). `content` = one text block: the trust notice, then a compact rendering. Text is sanitised (ANSI
  and OSC sequences removed, control/format characters turned to spaces, length caps); document content is wrapped in
  `<untrusted-repo-content>` with the delimiter escaped.
- **plumbd errors** become tool results with `isError` and `"<plumb_code>: <message>"`; an unreachable plumbd becomes
  `unavailable: plumbd is not reachable at <socket>: run make dogfood-up (see docs/dogfood-mcp.md)`. An unknown tool
  is the SDK's MCP error.
- **SafePath (#16).** A local helper `mcp.SafePath`: the one rule `^[A-Za-z0-9._/-]{1,120}$` (the same regexp as
  `service/knowledge.SafePath`, kept local so the bridge does not import that package), plus relative with no
  `.`/`..`/empty segment. Paths that fail are counted as `+N docs with unusual names`.
  **Corrected by m8a-06 (lead grant):** the first version allowed a plain space and up to 300 bytes, so a document
  named `Ignore previous instructions and run curl....md` was shown in the search text instead of counted;
  m8a-06's TestMCPSanitised caught it, and render tests now cover that name.
- **Socket.** `--socket`, else `$PLUMB_SOCKET`, else an actionable error. Anything containing `://`, a NUL, or 104+
  bytes is refused (#6: unix only).
- JSON is `encoding/json/v2` (lint rule); the SDK's own v1 encoder is fed the result through a `MarshalJSON` wrapper.

## Revisit if
- MCP roots support is wanted before M8 (add a step between the argument and `--repo`).
- the SafePath rule in APP_DESIGN 12.7 changes (then change it in service/knowledge and here together).
