# Idea: a product for running AI agent teams (SWAiRM as a product, beside Plumb)

Status: idea (PO, 2026-11-25). Not in v1 scope. A possible second product, and a possible company shape.

## The idea

Start a business that makes AI developer tools, with Plumb as one product. A second product turns the swarm tooling
we built to make Plumb (SWAiRM) into a real product: the layer that lets many AI coding agents work on one codebase at
the same time without breaking it, with people kept in control. It integrates with Plumb first, then with other AI
dev tools, and is sold to enterprise engineering teams on large contracts.

## Why we think it is real

We are living the problem. Building Plumb with a swarm taught us what breaks when agents work in parallel:
- agents edit each other's files, and the main branch goes red;
- work is lost when an agent is cut off mid-task;
- questions to humans get missed, or arrive as a flood;
- agents wait forever on processes that died, and leave zombie processes behind;
- token spend runs away with nobody noticing;
- timing checks give false results on a loaded machine;
- nobody can see at a glance what is happening;
- **partial handovers:** an agent reports a task done, but part of it was never built, and nobody notices until a
  person hits the gap (see below).

We have already built working answers to most of these. Teams adopting agents will hit the same walls.

## What the product does

- **Safe parallel work:** each task has its own isolated workspace and declared file scope. A guard stops agents
  editing outside it, and grants widen it on request.
- **Main branch always green:** one landing queue rebases, runs the checks and merges, one task at a time.
- **Nothing lost:** frequent checkpoints and handoffs, so any agent (or person) can resume a cut-off task.
- **People in control:** agents ask questions on one board. Default answers are applied after a timeout, routine
  questions are answered by convention, and people are notified only for real decisions. There are pause, resume
  and holds (for example "no UI tests while I am using the machine").
- **Honest operations:** supervised long jobs (no blind waiting), zombie clean-up, fair timing runs, and disk and
  load guards.
- **Cost control:** per-agent token and time reports, runaway detection, and model routing (cheap models for chores,
  strong models for hard work).
- **Visibility:** a live board of the work graph, who is doing what, what is blocked, and what landed.
- **Done means done (no partial handovers):** before a task counts as done, the product checks what the task promised
  against what actually landed, and turns every gap into a visible follow-up instead of letting it disappear.

## The partial-handover problem (PO, 2026-11-27)

The most expensive failure we hit is not a crash; it is work that everyone believes exists but does not. Examples
from building Plumb in one day:
- a task's plan said it would serve two reader operations; it landed without them, and the reader only failed when
  the PO tried it on a real repository;
- a "live indexing" task landed with its headline behaviour (documents visible within seconds) left out, recorded only
  as a "known deviation" in a file nobody was asked to read;
- thirty tasks built quickly in parallel each reported "ready", and the first real run failed because two of them did
  not fit together;
- agents marked work ready while saying "not run" or "partly done" deep in a long report.

What the product should do:
- **Promises are explicit:** every task carries a checklist of what it must deliver (operations, screens, behaviours,
  tests), taken from its plan, not from the agent's own summary.
- **Verify before done:** a check compares the checklist with what landed (is the operation served, does the screen
  exist, does the test exist and run) and with what the agent claims in its handover. "Ready" with gaps is not ready.
- **Gaps never vanish:** anything not done becomes a follow-up task on the board, owned and visible, and any feature
  that depends on it shows as "not built yet" rather than silently failing.
- **Cross-task promises:** when one plan says "task X provides Y for task Z", the product tracks that hand-off and
  flags it when X lands without Y.
- **Plain reporting:** the handover the person sees leads with what is missing, not with what went well.

Plumb helps here: a handover's "done" list is a set of claims about the code, which Plumb can check like any other
document claim (is this operation registered, does this file exist, does this test cover it).

## Integration with Plumb

Plumb knows what is true about a codebase; the swarm product does the work. Together:
- every task starts with a Plumb **capsule** for its area, so agents read the source of truth, not stale docs;
- before landing, the gate asks Plumb whether the change **contradicts a decision** or a recorded refutation;
- after landing, Plumb flags **documentation debt** the change created, and can create the follow-up task;
- task handoffs and decisions flow into Plumb as knowledge that people can search and ask about.
- on a greenfield project, Plumb's architect mode (`design/ideas.architect-mode.md`) designs the system with the agents, then hands the swarm a work graph whose promises Plumb verifies as code lands.

Other integrations: the coding agents themselves (Claude Code and others), git hosting and CI, issue trackers, chat
for notifications, and code review tools.

## The enterprise pitch

"Run AI agent teams on your codebase safely, visibly and within budget."
- **Governance:** who or what changed what, why, under which approval, with a full audit trail.
- **Policy:** file scopes, required checks, approval rules, and which models may touch which repositories.
- **Cost:** budgets per team and project, with measured spend and runaway alerts.
- **Data control:** runs on the customer's own machines or infrastructure; no code leaves unless they allow it.
- **Vendor-neutral:** works with any coding agent and model provider.

## Business shape (open)

A suite of AI developer tools under one company: Plumb (knowledge truth for codebases) and the swarm product (running
agent teams), sharing integrations and sold separately or together. A free or cheap individual tier could feed
enterprise sales.

## Open questions

- Is the swarm product a separate app, a service, or a mode of Plumb?
- Which part do enterprises pay most for: safety (green main), governance and audit, or cost control?
- Local-first like Plumb, or a hosted coordinator for teams spread across machines?
- How much depends on one agent vendor's features, and how do we stay neutral?
- Competition: agent orchestration features from the agent vendors themselves, and CI and code-hosting platforms.
