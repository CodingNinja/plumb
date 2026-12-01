# SITE plan: notes and acceptance

Plumb marketing website in site/ (Astro static + React islands), built on the Plumb Design System

Kept from the milestone's plan file when the tickets moved into swairm on 2026-11-29. The tickets are no longer in this repository: `swairm ticket list --milestone SITE --all` lists them. The text below is the plan's own, unchanged, so it may name commands and files of the old agent kit.

## Notes

1. Brief: site/BRIEF.md. Words: site/src/copy/*.ts (lead-written, read-only). Design system snapshot: site/design-system/ (read-only).
2. Runner: the site workflow launched by the lead (not milestone.workflow.js). Gate: cd site && npm ci && npm run check.

## Acceptance

1. cd site && npm ci && npm run check
