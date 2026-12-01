# m89-13: more CLI commands

- `plumb context | authoritative | docs-for | impact | history | freshness | instructions` wrap the knowledge.* ops of
  m89-05 (text, or `--json` for the raw result). No new ops. They are built by one helper (`readCmd`, internal/cli/reads.go).
- An argument is a file when it holds `/` or looks like `name.ext`; otherwise a topic (context, authoritative) or a symbol (docs-for).
- Text is written for people ("don't rely on", "may need a look", "an AI agent"), not the MCP wording; an old plumbd without the op says to update the app.
- Spec delta: `plumb impl-for` stays "not built" (no op exists for it).
- `plumb mcp` without a socket now uses the default socket (m89-05); the old test expecting a refusal was removed and the flag help fixed.
