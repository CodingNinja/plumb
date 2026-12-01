# Quality bar: Apple Design Award level, everywhere (PO 2026-11-27)

Plumb is built to win an Apple Design Award. Every screen, menu, sheet, string and interaction we ship is judged
against Apple's own apps (Mail, Finder, Notes, Xcode, Safari) and the best third-party Mac apps. If a choice would
look out of place in one of those, it is wrong. This applies to every task, not only UI tasks: backend work that a
user waits on, reads or recovers from is part of the experience.

Scope stays lean (v1 is for funding): build fewer things, each one to this bar. During the build, features whose
backend is not built yet may still look unfinished (see "Unbuilt" below); everything we do build meets the bar.

## 1. Native first
- SwiftUI/AppKit system components and layouts only: NavigationSplitView, Table, List, Form (.grouped), Inspector,
  toolbar, menus, popovers, sheets, alerts. No custom chrome, cards, colours or controls where a system one exists.
- Follow the Human Interface Guidelines. Where the spec and the HIG disagree, follow the HIG and record the spec
  delta in a decision file for PO approval.
- Settings: a `Settings` scene ("Settings…", ⌘,), toolbar tabs with SF Symbols, the window sized to the pane,
  changes apply instantly (no Save/Apply), and it reopens on the last pane.
- Windows: state restoration, native tabs (⌘T), full screen, sensible minimum sizes, toolbar customisation where it
  helps. Back/forward (⌘[ ⌘], swipe) wherever there is navigation.

## 2. Every command is reachable
- Every action is in the menu bar with a standard or memorable shortcut, in a context menu where it applies, and
  where relevant in the toolbar. Standard commands behave as users expect: Undo/Redo (⌘Z) for every user change,
  Copy, Find (⌘F), Select All, Print where it makes sense, and Close (⌘W).
- Full keyboard navigation: Tab moves through every control, focus rings are visible, the default focus is
  sensible, and Return and Esc do the default and cancel actions.
- Drag and drop and Quick Look where users expect them (files, links, documents).

## 3. Every state is designed
- Each view has deliberate loading, empty, indexing (not ready yet, with progress), error, offline and success
  states. It never shows a blank pane, a raw error, an error code, or a "can't find" that is really "not indexed
  yet".
- Feedback is instant: an action shows its result at once (optimistic where safe) or a progress indicator within
  ~100 ms. Never beachball: no work on the main thread that can take more than a frame. Long work is cancellable.
- Errors say what happened and what to do, in plain words, with a recovery action.

## 4. Words
- Plain, short, sentence case, in Apple's voice. Lead with what matters. No jargon or internal names (L1/L2, ledger,
  snapshot, derive, engine ids, task ids) in user-facing text: design/copy/finding-cards.md is the model.
- Never call non-AI output "AI". Never overstate certainty.
- Buttons that open a dialog end with "…". Destructive actions use the destructive role and a confirmation that
  says exactly what will be lost.
- Every string goes in an .xcstrings catalog. Plurals and numbers are localised (digit grouping, dates relative
  where natural).

## 5. Accessibility is part of done
- VoiceOver: every control and row has a meaningful label, value and hint; custom views expose the right roles;
  rotors for long content.
- Increase Contrast, Reduce Motion, Reduce Transparency and Differentiate Without Colour are all respected;
  meaning never relies on colour alone.
- Text scales with the reader size setting; nothing clips with long strings (test a pseudo-localised long string).
- Light and dark mode and every accent colour look intentional; check both.

## 6. Craft
- Typography, spacing and alignment come from the system and design/design.md; things line up on a grid.
- Motion is purposeful, short, interruptible, and off under Reduce Motion.
- SF Symbols at the right weight and scale; the app icon and empty-state art are consistent.
- Performance feels instant: scrolling at display refresh rate, launch to useful content fast, and indexing never
  blocking the UI (timing checks only warn during the build; the perf pass fixes them).

## 7. Unbuilt (during the build)
- Do not spend effort hiding or gating features whose backend is not built yet (PO rule). Where a screen needs a
  placeholder anyway, use one calm line ("Coming in a later version"), never a fake control that does nothing.
  The task id goes in the decision file or a help tooltip, never in the visible text.

## 8. How agents prove it
- Before reporting ready on any UI change: build the app, check light and dark, check keyboard-only use, check the
  VoiceOver labels in code, and render the changed screens to PNG with the existing snapshot tooling (not XCUITest
  while UI tests are on hold) under design/Renders/<area>/ for review. List what you checked in the handoff.
- Note any place you knowingly fell short of this bar under "Not done" in the handoff. Don't hide it.
