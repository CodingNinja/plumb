# sys-map-ui: the Systems map view

## What it is
`SystemsMapView` (PlumbShell Knowledge/Map/) draws `systems.graph`: systems as rounded shapes, connections as curves with
arrowheads, line weight from `strength`. It is self-contained: it takes `scope`, the window's `backend`, `documentOpening`
and an `open(systemKey)` closure. No Knowledge file outside Map/ was touched.

## Choices (and why)
- **Backend call without touching ShellBackend.** `ShellBackend` (Core/) has no `systemsGraph`, and Core/ is outside this
  task's scope. `SystemsMapSource.swift` adds an internal protocol `SystemsGraphProviding` and conforms
  `PlumbClientShellBackend` to it through its public `client`. Any other backend (fixtures, tests) isn't a provider, so the
  map shows the "can't reach Plumb" state with Try Again, never a made-up picture. Cleaner later: add `systemsGraph` to
  `ShellBackend` (+ the default "unavailable" in ShellBackend+Library.swift and the fixture backend) and delete the
  protocol; `SystemsMapModel.init` is the one place that changes.
- **Layout.** Layered, left to right (`MapLayoutEngine`): loops are broken at the line that closes them (walk from
  systems nothing points at, in key order), columns by longest path, sources pulled beside their first target, four
  barycentre sweeps per column, columns of more than 12 split into side-by-side sub-columns. Systems with no connections sit
  in a dashed-outline grid under the map, under the heading "Not connected to other systems". No randomness, no clock: same
  input, same picture. Computed once off the main thread (`Task.detached`), kept in a 3-entry cache keyed by the content of
  the answer.
- **Drawing.** One `Canvas` (lines, arrowheads, systems, titles) inside an `Animatable` wrapper so a zoom step animates
  without any re-layout. Only what is in view is drawn; past 140 systems in view, or when a system is narrower than 70
  points on screen, titles are left out until the person zooms in (shapes only). The body does no work; the VoiceOver
  elements are a separate view with plain inputs, so panning never rebuilds them.
- **Hover and pick.** A system under the pointer lights up it and its connections (the rest steps back). A line under the
  pointer (within 7 points) opens the side panel with its words and up to 5 pieces of evidence, each a button that opens
  the document at the line. Leaving a line keeps its panel for 0.45 s so the pointer can reach the panel. Clicking a system
  picks it; its panel lists its connections (each one click from its evidence) and "Open <system>".
- **Zoom.** Pinch, Option/Command + scroll wheel, the three buttons in the bar, and ⌘+ (also ⌘=), ⌘−, ⌘0 as hidden
  shortcut buttons while the map is on screen. Zoom steps animate (0.28 s); under Reduce Motion they become a 0.1 s
  fade out and back with no movement. Pinch, scroll and drag are direct manipulation and are not animated.
- **Keyboard.** The map takes focus on click. Arrow keys jump to the nearest system in that direction, Tab and Shift-Tab
  go through reading order and let focus leave after the last system, Return opens, Esc closes the panel/pick.
- **Words.** Edge labels are the backend's. Nodes say "3 connections". Under every state a quiet line says the map is
  drawn from links between documents (thicker lines = more links) and that Plumb doesn't read connections in code yet; with
  `more_edges` a second line says how many weaker connections aren't drawn. "Not ready" and "No connections" use StateView;
  the backend's `state_text` is used as the message when present.

## Spec deltas for the PO
- ideas.systems-redesign.md says each line reads "Billing uses Accounts". The backend (decisions/sys-map-backend.md) says
  "Billing's documents refer to Accounts" on purpose, since the evidence is document links, not code. The map follows the
  backend. Arrowheads point at the system that is referred to.
- "Double-click zooms into its System page" is `open(systemKey)`; the lead decides what that does.

## Not measured
Frame cost with hundreds of systems and 1000 lines (nothing was run; timing checks only warn). Layout cost on a large
snapshot. The 140-title budget and 7-point line reach are guesses.
