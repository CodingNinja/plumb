# Idea: Systems, three ways to see them

Status: approved by the PO (2026-11-27). The bar is an Apple Design Award (design/quality-bar.md, CLAUDE.md).

## The problem
The Systems screen today is a developer's list with a coverage treemap. Someone who isn't technical opens it and sees
rows of names, seals and percentages. They can't tell what each system is, which ones matter, or how they fit together.

## Three views of the same systems (View › as Gallery / Map / List, ⌥⌘1-3, as in Documents)
1. **Gallery (default for readers).** One card per system, like Photos' Albums or the App Store's cards:
   - its name and a one-line plain description of what it does (from the system's summary);
   - a health line in words ("Docs up to date", "2 things need a look");
   - how many documents and decisions it has;
   - any mark on a card has text beside it or a tooltip that says what it means and what to do.
   Clicking a card opens the System page. Empty state: "No systems found yet" plus what Plumb is doing about it.
2. **Map.** The systems as labelled shapes with lines showing which ones depend on which, so the person can see how the
   parts connect. Pinch or ⌘+/⌘− to zoom; double-click or Return on a system zooms into its System page. Each line
   says in words what the connection is ("Billing uses Accounts"). The keyboard moves between systems, and VoiceOver
   reads each system with what it connects to. With Reduce Motion on, the zoom becomes a cross-fade.
3. **List (default for the developer profile).** Today's list, kept as it is, seals included.

Profiles only choose the default view and never hide one (design/ideas.user-profiles.md).

## What's needed underneath
- Gallery: nothing new; it uses the data the list already loads.
- Map: there's no data yet on how systems connect (SystemSummary has no dependencies; b2-24 recorded "no data" for
  locked dependencies). It needs a backend op, systems.graph, that returns the edges between systems with a plain
  label and the evidence behind each one. It should be computed during indexing, never while the user waits. Until
  that op exists, the map isn't built yet. It shows a "not built yet: sys-map-backend" note, not a fake picture.

## Build order
1. sys-gallery: the Gallery view, the view switcher and the profile defaults (Sonnet).
2. sys-map-backend: the systems.graph op (Sonnet, or Opus if the dependency evidence turns out to be hard).
3. sys-map: the Map view built on that op (Sonnet).
