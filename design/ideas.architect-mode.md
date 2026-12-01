# Idea: Architect mode — Plumb designs a greenfield system with an agent team, then tracks the build

Status: idea (PO, 2026-11-27). Not in v1 scope. Pairs with the swarm product (`design/ideas.swarm-product.md`).

## The idea

Today Plumb answers "what is true about this codebase?". On a brand-new project there is no code yet: the design
documents are the system. Architect mode lets a team of AI agents (with people in charge) design a whole system in
Plumb first, keeping the design coherent and checkable, and then build it with the swarm product while Plumb shows how
far the code has got and where it drifts from the design.

One body of knowledge, three lenses:
- **Architect lens:** the design is the truth. Plumb keeps it complete, consistent and decided.
- **Build lens:** the same design checked against the code. Plumb shows what is built, verified, missing or drifting.
- **Product user lens:** the same system seen as its users see it. What can a person actually do with it today, and
  does it work? (PO, 2026-11-27.)

## Architect lens: what Plumb adds while designing

- **A structured design, still in plain documents:** components (planned subsystems), the interfaces and contracts
  between them, requirements, constraints (scale, latency, security, cost), decisions with the options considered,
  risks and open questions. Markdown with light structure, so people and agents read and edit the same files.
- **Decisions that stick:** agents propose alternatives; a person decides; Plumb records the rejected options and their
  reasons and stops agents re-proposing them (existing decisions, ideas, tripwires and prior-rejection checks).
- **Coherence checks as findings:**
  - a requirement no component covers; a component no requirement needs;
  - interfaces that do not match on both sides; dependency cycles; layering broken;
  - constraints that contradict each other ("must run offline" vs "calls the hosted API");
  - decisions that are superseded but still referenced; open questions blocking a component.
- **Agent briefings:** every component gets a capsule (its purpose, interfaces, decisions, constraints) that an agent
  reads before designing or building it, through the tools agents already use to ask Plumb.
- **People in control:** agents propose design changes; only a person accepts them (the existing rule that only humans
  change truth).

## Build lens: from design to working code

- **Plan to work:** the design turns into a dependency-ordered work graph (component by component, interface first),
  handed to the swarm product as tasks with explicit promises taken from the design.
- **Promises become claims:** every "component X provides operation Y", "uses database Z", "meets latency L" is a claim
  Plumb checks against the code as it lands (the same engine as document claims and "show the code behind this
  section").
- **Progress you can trust:** each component shows planned, in progress, built, verified; verified means the claims
  check out against the code and its tests exist, not that an agent said "done". This is the partial-handover fix
  (`design/ideas.swarm-product.md`) applied at the root.
- **Drift both ways:** code that contradicts the design becomes a finding; a design change that existing code no
  longer matches becomes follow-up work. Nothing silently diverges.
- **Today for builders:** what is blocked, what drifted, which promises are still unbuilt, which decisions need a
  person.

## Product user lens: what the product does for the people who use it

The architect and build lenses can both say "done" while a user still cannot do the thing. (Building Plumb: features
built and landed that failed the first time the PO tried them on a real repository.) This lens keeps the user's view.
- **Features and journeys as the unit:** "a user can open a finding and see the lines that caused it", written as
  user journeys with acceptance steps, each linked to the components and interfaces that make it work.
- **Can a user do X today?** Each journey shows promised, built, works (checked by an end-to-end or UI test, or by a
  person trying it), with the date and how it was checked. Built is not works.
- **Gaps users would hit:** a journey whose pieces are built but never connected (an operation the screen calls but
  nothing serves), a screen with nothing behind it, a feature that only works on demo data; shown as findings, not
  discovered by testers.
- **User-facing truth:** help text, onboarding, release notes and in-app copy checked against what actually ships
  (the same claims engine), and written for someone who has never seen the product.
- **Tester loop:** what testers tried, what they reported, and which journeys their reports touch, so feedback lands
  on the right component and task.

## One dependency graph underneath (PO, 2026-11-27)

All three lenses read one internal dependency graph instead of three separate lists:
- **Nodes:** requirements, user journeys, components, interfaces and contracts, decisions, constraints, risks, open
  questions, documents, code (files and symbols), tests and tasks.
- **Edges:** "journey needs component", "component provides interface", "component depends on component", "decision
  constrains component", "test checks journey", "task builds component", "code implements interface", "document
  describes component".
- **What it powers:** coverage (every requirement and journey reaches code and a test), build order (topological order
  of components and interfaces for the work graph), impact ("what breaks or needs re-checking if this changes"),
  progress roll-ups (a journey works only when everything it depends on is verified), blocking (an open question
  blocks every component under it), and drift (an edge the design claims but the code does not have).
- **Built on what exists:** Plumb already keeps a relationships graph with typed edges and evidence, a graph reader
  with traversals, and an impact engine (M5). This extends the node and edge kinds; the graph stays derived from the
  documents and code (rebuildable), with human decisions kept in the ledger as today.
- **Scale:** the same rules as the rest of Plumb (large repositories, many branches): incremental updates, no full
  recomputation for a small change.

## How it fits the products

- **Plumb** holds the truth: what should exist (architect lens) and what does exist (build lens).
- **The swarm product** does the work: it takes the work graph, runs agents in isolated workspaces, lands their work,
  and asks Plumb before marking a task done.
- Together: design with agents, build with agents, and always know how far the system really is.

## Scope (light)

| Piece | Notes |
| --- | --- |
| Architecture document conventions (components, interfaces, requirements, constraints) | Plain markdown plus light structure; adapters like today's ADR and agent-file adapters |
| Coherence rules (coverage, interface match, cycles, contradictory constraints) | New deterministic engines on the existing framework |
| Planned-vs-built status per component, from claims checked against code | Builds on claims, subsystems and the implementation pane |
| Work graph export to the swarm product | Tasks with promises; done = verified by Plumb |
| Architect, Build and Product user lenses in the app | The app already has a lens catalogue |
| User journeys with acceptance steps, linked to components; "works" checked by tests or a person | Product user lens |
| One dependency graph (requirements, journeys, components, interfaces, decisions, code, tests, tasks) | Extends today's relationships graph and impact engine |
| AI help (draft designs, compare alternatives, explain gaps) | Optional; through the AI router, always labelled |

## Open questions

- How much structure in the documents before it stops feeling like writing prose?
- Does Plumb store a design model, or derive it from the documents every time (today's approach)?
- Who reviews design changes proposed by agents, and at what granularity?
- Greenfield first, or also "re-architect an existing system" (design lens over a real codebase)?
- Where the line sits between Plumb (truth) and the swarm product (doing) for the work graph.
