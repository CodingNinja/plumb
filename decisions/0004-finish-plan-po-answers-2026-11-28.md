# Finish plan: PO answers 2026-11-28

Date: 2026-11-28 · By: @pm

## Decision

The finish plan design/plans/finish-plan-2026-11-28.md (fp-NN tickets) is the roadmap. Dogfood on this repo uses a SEPARATE plumbd with data dir ~/.plumb-dogfood-2; the installed /Applications/Plumb.app is never touched. Three agents at once for fp work (one GO, one MAC, one UIT). Timeline is FULL in v1 (Change Report, version compare, view at commit). WP7: Plumb opens on the checked-out branch. Undo of Apply is built. The four text-only Settings panes are built, not hidden.

## Why

PO answered Q1-Q3 in the planning session; the rest is settled by platform convention (Xcode/GitHub Desktop show the checked-out branch; HIG: changes are undoable; rule: don't hide unbuilt features).
