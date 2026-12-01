# Idea: user profiles (who is reading) set the default view

PO 2026-11-27. Status: decided in principle; the first place it applies is the folder page (design/ideas.directory-links.md §6.1).

## The idea
Plumb serves very different people: developers, and (likely its biggest group) people who are not technical:
product owners, designers, writers, managers. Plumb asks once, kindly, "How will you use Plumb?" and the answer
sets the defaults: which view a page opens in, how things are worded, how much detail shows. It never locks
anything away: everyone can switch any page to the other view at any time.

## Rules
- **A profile only sets defaults.** Every view is available to everyone, one click or a View menu item away
  (as Finder's view options, Calculator's Basic and Scientific). No feature is hidden behind a profile.
- **Starting profiles:** "I'm a developer" and "I'm not technical". More can come later (for example "I lead a
  team") without changing the model.
- **Asked once at first launch,** changeable in Settings › General. A per-window choice (for example Overview
  vs Files on a folder page) overrides the default and is remembered like Finder's view settings.
- **Wording follows the profile where it matters:** the non-technical profile uses plain words ("project",
  "version", "copy you're working in", "things that may be out of date") where the developer profile uses
  repository, branch, worktree, findings. One string catalogue, two registers, chosen by the profile.
- **An app preference, not a service setting** (design/plans/daemon-settings.md): it describes the person and
  the UI, so it lives in the app (UserDefaults), never in plumbd.

## First slice
The folder page with Overview and Files (directory links). Next candidates: Today (plain summary vs the triage
list), the document reader (hide raw paths and commit ids), the sidebar labels.

## Seam to keep now
A `UserProfile` app preference read through one place (the default view and the word register ask it), so later
profiles or a team-set default are additive.

## Showing when the profile chose (PO 2026-11-27: "visually highlight when a profile is dictating a decision")
Principle: quiet, honest, and gone the moment the person chooses for themselves. A choice the app made for you
carries a small mark; a choice you made carries none. Apple precedent: Focus filters show the Focus glyph where a
Focus is shaping what you see; managed settings show "set by your organisation"; Safari shows the Reader glyph only
when it applies.

- **Each profile has an identity:** a glyph and a tint, used everywhere the profile shows.
  - Developer: `chevron.left.forwardslash.chevron.right`, indigo.
  - Not technical: `book.pages`, teal.
  - Both pass contrast in light, dark and Increase Contrast, and are never the only signal (text and tooltips carry
    the meaning).
- **The profile mark:** the profile's glyph in a small tinted circle (a "seal"). It appears at the trailing edge
  of a control whose current value came from the profile, for example on the folder page's Overview | Files
  switcher. Hovering shows: "Shown as Overview, picked for you because you use Plumb as a reader. Change it here,
  or in Settings › General." Clicking it opens a small popover with the same sentence, plus "Always use Files"
  and "Change profile…".
- **It leaves when you choose:** switching the view yourself removes the seal with a soft fade and scale. That
  window now remembers your choice. "Use profile default" in the View menu brings the seal back.
- **One place to see them all:** Settings › General shows the profile as two large cards (glyph, name, one line
  of what changes), with "What this changes" listing every default the profile sets, each with its seal.
- **First launch:** a single sheet, "How will you use Plumb?", with the two cards. Choosing one shows the seal
  animate into the toolbar, so people learn the mark once. "Not now" defaults to the non-technical profile, with
  the seal visible.
- **Accessibility:** the seal is one VoiceOver element, "Chosen by your profile, Reader. Button." Reduce Motion
  turns the animations into cross-fades.
- **Never:** banners, nag text or badges on things the person set themselves.
