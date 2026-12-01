# M0c plan: notes and acceptance

Repository restructure: backend / protocol / clients (design/repo-layout.md)

Kept from the milestone's plan file when the tickets moved into swairm on 2026-11-29. The tickets are no longer in this repository: `swairm ticket list --milestone M0c --all` lists them. The text below is the plan's own, unchanged, so it may name commands and files of the old agent kit.

## Notes

1. Runs only when no other agent is running, after M0b is tagged and before the Go M2 plan. design/repo-layout.md is the spec for this milestone; read all of it.
2. History must survive: use git mv for every move, never delete-and-add. Decision records in decisions/ keep their original paths (they are history).
3. Spec files: you may edit only the path tables named in your task (AM1 §4.3, BUILD_PROMPT §5 and the Makefile table in BUILD_PROMPT §8.9 if present). Diff and read every removed line before committing.
