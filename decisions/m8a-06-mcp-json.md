# m8a-06: the plumb MCP server is registered at project scope (.mcp.json)

## Context
Agents working in this repository should reach Plumb's knowledge tools through `plumb mcp`. Claude Code can register
an MCP server at local, project or user scope.

## Decision
- Project scope: `.mcp.json` at the repository root, committed, exactly what
  `claude mcp add --scope project plumb -- '${HOME}/.plumb-dogfood/bin/plumb' mcp --repo auto --tools core --socket '${HOME}/.plumb-dogfood/data/run/plumb.sock'`
  writes (the file was produced by that command in a scratch directory and copied here). Single quotes keep `${HOME}`
  literal, so the file holds no user-specific path; Claude Code expands it at launch.
- Claude Code asks each user to approve a project server the first time (and again when `.mcp.json` changes). That
  approval is the person's choice; this task does not write `.claude/settings.json` (`enabledMcpjsonServers`) and
  nothing is written to user-scope Claude config.
- `--repo auto` makes the working directory pick the repository, so an agent in a worktree gets its own worktree
  snapshot from the one shared daemon; `--tools core` lists only search, get_document and list_decision_docs.

## Why
Project scope is the convention for a server a whole team's agents should have: it is versioned with the repository,
reviewed like code, and needs no per-user setup beyond `make dogfood-up` and one approval. User scope would hide the
setup in a home directory; local scope would not be shared.

## Revisit if
The release build installs `plumb` somewhere else (then the command path changes), or `plumb mcp` learns to find the
daemon's socket by itself (then `--socket` can go).
