# Idea: merge many Plumb workspaces into one source of truth

Status: noted (PO 2026-11-27). Not scheduled.

## The situation
Several folders each hold their own analysis of related material, for example ten folders each studying the
decompile of a different firmware build or vendor variant. Each has its own Plumb index, with its own documents,
decisions, findings and systems. Much of it overlaps: the same functions, structures and protocols are described
several times, sometimes in agreement and sometimes not. The goal is one unified decompile, a single source of truth,
with Plumb helping to build it and keep it honest.

## The idea
Plumb reads the separate workspaces side by side and helps the person converge them, without forcing a merge.
- **One view across workspaces.** Add the folders as members of one combined workspace. Search, Systems and
  Decisions span all of them, and every result says which workspace it came from.
- **Match the same thing across copies.** Recognise when two workspaces describe the same function, structure or
  constant: by name, address or signature, similar code, or links to the same material. Each group of matches
  becomes a candidate unified entry.
- **Show agreement and conflict in words.** For each candidate: "7 of 10 analyses agree on this name", "2 disagree
  about the size of this structure", "only firmware B has this function". Conflicts become findings that need a look,
  with the competing statements quoted side by side.
- **Build the unified record gradually.** The person (or an agent) accepts a name, description or decision for the
  unified version, and Plumb records which sources it came from and why it won. Nothing is overwritten in the source
  workspaces.
- **Stay true as the sources change.** When one analysis learns something new, Plumb flags the unified entries it
  affects ("May be out of date: firmware C now names this differently").
- **Agents help converge.** Agents can be given a briefing per conflict, with all versions and their evidence, and
  can propose the unified entry. The proposal waits for a person to accept it.

## Seams and cautions
- Workspaces stay separate stores. The combined view is a federation layer with stable cross-workspace identities,
  not a copy of everything into one database.
- Matching rules are pluggable: decompiles need address and signature matching, ordinary docs need content and
  links. AI matching is optional, never required.
- Scale: tens of workspaces with large indexes. Match at index time, never across everything on every request.
- Provenance on everything: every unified statement can say where it came from.

## Questions for later
- Is the unified version a new Plumb workspace (files on disk the person owns) or a view only?
- How should variants be modelled: one truth with per-firmware differences, or separate truths that share parts?
