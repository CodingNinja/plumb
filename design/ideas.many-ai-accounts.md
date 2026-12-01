# Idea: many AI accounts, one shared memory (future)

PO 2026-11-27. Status: idea, not scheduled.

## The use case
Some people run several AI coding subscriptions at once, for example two or three Claude Code accounts, plus Codex
or another tool. Each has its own token limits. Plumb becomes the shared memory between them: what one account's
agents learned, decided or changed, the others can pick up without re-reading the repository. For these people,
Plumb saves real money and makes it possible to hand work across limits.

## What it could mean
1. **Answers shaped to the asker.** Plumb's agent tools adapt their output to who is asking:
   - A smaller or cheaper model gets more inline: the excerpt, the decision text, the "why".
   - A stronger model gets a short answer with pointers, file and line, to open itself.
   - The asker states its model or tier, or Plumb infers it from the client. A sensible default applies when unknown.
   - Budgets for length and verbosity are a per-tier setting.
2. **Sessions grouped by account.** Where Plumb shows AI sessions (any tool: Claude, Codex, others) it records and
   shows which account, organisation or workspace each came from, as a neutral "account" label that every tool
   maps onto. People can filter by it and see knowledge flow between accounts ("learned in account A, used in B").
3. **Handover across limits.** When one account nears its limit, the next can start from Plumb's briefing of where
   the work stands. That briefing is the same receipt the agents feature already plans.

## Seams to keep now (cheap)
- Agent-session records carry an optional, provider-agnostic `account` field (opaque label plus the tool it came
  from), not tied to any one vendor's notion of org.
- Tool replies are built from structured parts, so a verbosity tier can choose which to inline without new tools.

## Open questions
- How the asking model identifies itself reliably (the client says it, a hook adds it, or settings name it).
- Privacy: account labels may be personal; keep them local unless the person shares them.
