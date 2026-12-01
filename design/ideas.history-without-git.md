# Idea (v2): the full Plumb experience for folders that are not git repositories

Status: idea (PO, 2026-11-26). After funding, not in v1. v1 indexes plain folders (mp-19, mp-20) but turns off
everything that needs history: Timeline, document history, section diffs, drift since a commit, authorship, and
the change reports built on them.

## The problem

Many real knowledge folders are not git repositories: analysis dumps, research notes, exported wikis, shared
drives, folders an agent writes into. They often hold more notes than a code repo, and they change constantly, so
they need Plumb's history-based features the most. Today Plumb can say what is there, but not what changed,
when, or who changed it.

## Directions to weigh

- **Plumb keeps its own history.** On every observed change, Plumb stores a content-addressed snapshot of the
  changed knowledge files in its own data directory, never in the folder. Each snapshot is a lightweight "commit"
  with a time, the changed paths and an inferred author. Timeline, history and diffs then work as they do on git.
  Costs: disk space (deduplicated content, retention rules), and history starts at the moment Plumb first sees
  the folder.
- **Shadow repository.** The same idea using a private git repository outside the folder, with its work tree set
  to the folder (`--git-dir` elsewhere). Reuses the git path almost unchanged; must never write into the folder.
- **Import what history exists.** Use file timestamps, OS versions (Time Machine, APFS snapshots, cloud-drive
  revision history) or tool exports to backfill a rough history when a folder is first added, clearly labelled
  as inferred.
- **Authorship without commits.** Infer who changed a file from agent session records, hooks and the editor or app
  that wrote it. Present it as inferred, never as fact.
- **Offer git, never impose it.** One click to start tracking a folder in git, with a clear explanation, for users
  who want real history. Plumb itself still never writes the folder without an explicit user action.

## Questions

- Retention and disk budget for Plumb-held history, especially for large or fast-changing folders.
- How inferred history is labelled, so it is never mistaken for recorded fact (the epistemic vocabulary applies).
- Folders shared between machines or people: whose observation counts?
- Privacy: snapshots of notes stored outside the folder must follow the same confidentiality rules.

## Seams v1 already has

All repository access goes through one source interface (S27), plain folders have their own implementation
(mp-19), and history consumers read commits through the index, not git directly. A Plumb-held history would be
another source behind the same interface.
