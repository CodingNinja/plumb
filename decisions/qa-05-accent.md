# qa-05: the accent colour follows the user's system accent (DS-05, ENG-08, X-03)

Status: done by convention (HIG), PO may overrule.

## Spec delta
APP_DESIGN §5.4 defines `accent` as a fixed indigo (#4A52D4 light, #8188FF dark; HC #3A41B8 / #A3A8FF).
Plumb now resolves `Color.ds.accent` to `Color.accentColor` and `DSPlatformColor.ds.accent` (NSColor) to
`NSColor.controlAccentColor` (UIKit: `UIColor.tintColor`).

## Why
- HIG, Color: "respect the user's accent colour"; quality-bar §5 "every accent colour looks intentional".
- Mail, Finder, Notes, Xcode: selection, checkboxes, links and focus all use the user's accent. Plumb's text
  selection and system controls already did; our own checkboxes, search tint, evidence tint, unread dots and pin
  focus ring were fixed indigo next to them, so with an orange accent the app showed two accents.
- Indigo is not lost: the app's `AccentColor` asset is indigo, so a user on the Multicolour accent (the macOS
  default) still sees Plumb indigo everywhere. The table value still drives the CSS export and contrast tests.

## How
- `scripts/gen-ds-colors.py` has a `SYSTEM` map; tokens in it emit the system colour, plus `<token>Brand`
  (`Color.ds.accentBrand`, `DSPlatformColor.ds.accentBrand`) for the fixed asset value, for art/exports that must
  not change. Source-compatible: `accent` keeps its name and type.

## Notes for other screens
- TextKit callers that cache `NSColor.ds.accent` as a CGColor must re-resolve on
  `NSColor.systemColorsDidChangeNotification` to follow a live accent change (Reader tints; owner: reader tasks).
- Snapshot tests render with the test machine's accent (blue on a machine with no app AccentColor in the test
  bundle). Renders that must be stable can use `Color.ds.accentBrand` or `.tint(...)`.
