# b2-13: how the reader follows links

## Context
PO bug 2026-11-27: links and code mentions in the Mac reader did nothing on click. The renderer stores them as
`plumb.linkTarget` runs (not NSTextView links), and the text view had no click handling. Hover peeks existed.

## Decisions
1. **One decision function, `ReaderLinkAction.resolve(link, currentDocUID:)` (PlumbRender).** Pure, tested per kind:
   resolved doc link -> `openDocument` (same document -> `goToAnchor`); source file, directory or symbol with a file ->
   `openSource`; external -> `openExternal` (http, https, mailto only: another app's scheme is never launched);
   broken -> `unavailable(reason)`; footnote marker -> `goToBlock`; image, unchecked link with no address -> `none`.
2. **Hit-testing lives in the text view** (`ReaderTextView+Links`): the hover peek and the click share `linkHit`. A plain
   click follows when the button comes up on the same link with nothing selected (dragging still selects; Shift extends,
   Control opens the menu).
3. **One opener for every in-app link open: `LinkOpener.open(target:modifiers:)` in PlumbShell** (lead addition). It reads
   `LinkOpenPreference` (`UserDefaults` key `reader.openLinksIn`, values `sameTab` default, `newTab`, `newWindow`) and puts
   the Safari/Finder modifiers on top: plain click = preference, Command = new tab, Option or Option-Command = pop-out
   window. Sources go to the editor and web addresses to the browser whatever the placement. b2-14 adds the Settings
   control for the key; the reader is the only caller so far.
4. **Same tab = this reader window navigates** with its own back/forward stack (`ReaderWindowModel.backStack`), wired to
   the shell's Back/Forward (`ReaderWindowCommandTarget`). The reader window is a `DocumentRoute` window with no
   `WindowModel`, so the lead's "push onto WindowModel.backStack" has nothing to push onto yet; b2-14 builds reader
   back/forward and tabs and may replace this stack (the seam is `followInSameTab`/`goBack`/`goForward`).
5. **New tab falls back to the same tab** until b2-14 passes `newTab` to `LinkOpener.Host` (native tabs not built).
6. **Broken links do not navigate, even `missing_anchor` whose document exists** (brief). Click shows the reason in a
   popover at the link; hover shows it as a tooltip. Wording in `ReaderLinks.xcstrings`, plain language.
7. **Quality bar:** pointing-hand cursor rects and tooltips for links in the laid-out viewport (rebuilt at install and scroll
   stop); soft accent tint on hover; Tab / Shift-Tab step through links with a focus ring (Safari's "press Tab to highlight
   each item"), Return follows (Command new tab, Option new window), Esc lets go, Tab past the last link moves to the
   next control; context menu Open Link, Open Link in New Tab, Open Link in New Window (documents), Copy Link
   (documents copy a `plumb://` link); VoiceOver: link elements have role Link and press follows; new Links rotor.

8. **Hover (PO bug 2026-11-27, supersedes the tint in 7):** no background on hover. Hover = the pointing hand plus the link's
   underline taking the link's own colour (a rendering attribute, per glyph run, so a wrapped link is right line by line and a
   code span keeps its single fill). The pattern (dotted/dashed) stays: TextKit keeps the stored pattern. The keyboard focus ring
   is one rounded outline per line fragment, tight to the glyphs (ascender to descender, from the segment baseline).
9. **Cursor (PO bug):** NSTextView ignores cursor rects added by a subclass for links, so `ReaderNSTextView` decides the cursor
   itself: `cursorUpdate` and `mouseMoved` (tracking area with .cursorUpdate/.mouseMoved/.inVisibleRect) set the pointing hand
   over an actionable link (`ReaderTextView.cursor(atViewPoint:)`), else the I-beam; it is also refreshed on every scroll tick,
   scroll stop and install (`refreshPointerCursor`), for a pointer that did not move. Cursor rects for links were removed
   (tooltips remain).

## Spec deltas for PO approval
- APP_DESIGN 4.5.9 says nothing on clicking; this follows Safari/Mail. "Open in New Tab" is in the menu but falls back to
  the same tab until native tabs exist.

## Revisit if
- b2-14's back/forward or tabs land: replace `ReaderLinkStop` stacks and pass `newTab`.
- The directory case (`common`) should reveal in Finder instead of the editor: not measured what plumbd's editor.open does
  for a directory.
