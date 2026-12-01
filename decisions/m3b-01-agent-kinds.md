# m3b-01: one agent-kind vocabulary (core/agentkind)

## Context
Three spellings of the same agent were in play: the ledger schema's `agent_sessions.agent` vocabulary
(`claude-code | codex | cursor | copilot | gemini | unknown`, ledger.sql), M2's git/history `AgentClaude = "claude"`
(written to `commits.agent_kind`), and the entropy fixtures' `claude_code` (expectations and ledger seeds).

## Decision
- `backend/internal/core/agentkind.Kind` is the one vocabulary, spelled as in the ledger schema:
  `ClaudeCode "claude-code"`, `Codex`, `Cursor`, `Copilot`, `Gemini`, `Unknown`. The zero value `""` means no agent
  evidence (a human commit) and is not `Valid()`.
- `Parse(s)` accepts the canonical spellings and, as input only, `"claude"` and `"claude_code"` (both map to
  `ClaudeCode`). Matching is exact and case-sensitive; anything else is `("", false)`.
- Plumb writes only canonical spellings. m3b-07 switches git/history (and `repo.Commit.AgentKind`) to `agentkind`.
  Fixture and seed values go through `Parse` when read (m3b-22, expectation checks).
- Existing `commits.agent_kind = 'claude'` rows need no migration: the index is derived, so the next index build
  writes `claude-code`. The ledger never held `claude` (its vocabulary was already canonical).

## Why
The ledger is authoritative and its vocabulary was fixed first; the index is rebuildable, so aligning the index to the
ledger costs nothing, while the reverse would need a ledger migration. One parser keeps the older spellings readable.

## Revisit if
A new agent kind is needed (add it here, to the ledger schema comment and to `AgentSignatures.json` together), or a
stored ledger row turns out to carry a non-canonical spelling.
