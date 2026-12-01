# qa-01: menus and commands

Audit items APP-01, APP-02, APP-05, APP-06, APP-07, APP-08, APP-10, APP-12, RDR-08, MBX-02 (menu side).

## Decisions
- **Copy Link is ⌥⌘C** (Finder's "Copy as Pathname" chord); ⌘C is the system's Copy and no registry entry may take it
  (a test enforces it). Copy Archive Commands moved from ⌥⌘C to ⌃⌘C to make room.
- **The Judge menu is "Finding"** ("Thing to Check" for the plain profile; `menu.judge.plain`). The registry id/enum
  case `judge` is unchanged (UI tests and the dump use it). Its items are grouped as Mail's Message menu: Why? / Next /
  Previous, then **Mark As ▸** (nouns: Confirmed Problem, Verified, History, Possible Problem, Intentional…, Intentional in
  This Document, Intentional in Similar Documents, Working Notes, Superseded By…, Document as History), then the row
  actions (Done, Snooze, Keep, Archive Candidate, Mark Session Reviewed, Finding Only) and Dismiss. The Keyboard
  Shortcuts window keeps the full verb titles ("Mark Verified"); only the submenu uses the short `cmd.<id>.markAs`.
- **New chords for the row actions** (⌃⌘ + a key, so they work wherever the focus is; the single letters belong to the
  focused card): Done ⌃⌘↩, Snooze ⌃⌘Z, Keep ⌃⌘K, Mark Working Notes ⌃⌘N, Superseded By… ⌃⌘U, Archive Candidate ⌃⌘B,
  Mark Session Reviewed ⌃⌘R, Finding Only ⌃⌘O. ⌃⌘A (Mail's Archive) is reserved by `go.alignment`, ⌃⌘D is the system's
  Look Up. They call `TriageTarget.perform` (the TriageController's existing API) and are enabled only while the focused
  card offers the action.
- **Menu words (APP-07):** Refresh Repository, Not Merged Yet, Show/Hide AI Suggestions, Text Style, Next/Previous Note.
- **View > Lens is not drawn** while only one lens ships (`ShellCommands.hasSeveralLenses` reads the registry, so it
  returns when `view.lens.learn` ships). The toolbar's "Lens: Build" is WindowToolbar's (not in this scope).
- **Help:** Plumb Help (⇧⌘/), Keyboard Shortcuts, Show Mark Key, Send Feedback…. Send Feedback opens a mail with only the
  Plumb and macOS versions. **PO to confirm the real addresses:** `HelpLinks.help` (`https://plumb.app/help`) and
  `HelpLinks.feedbackAddress` (`feedback@plumb.app`) are placeholders for the product's real help site and mailbox.
- **Find (APP-01, RDR-08):** already on master from b2-34 (Edit > Find ▸ Find…, Find Next, Find Previous, Use Selection for
  Find, routed by `FindCommandTarget` to the reader's find bar or the list's search field). Use Selection for Find still
  has no chord (⌘E is Open in Editor): spec conflict from b2-34 stays open for the PO.
- **Print (APP-12):** File > Print… ⌘P for the reader. The reader's text view is TextKit 2, so the print goes through an
  off-screen TextKit 1 text view holding the same attributed text, at paper width, in the light appearance. Tables and
  diagrams (hosted views) print as blank space for now.
- **Reader submenu merged into View (APP-12):** Rendered, Source, Changes Since Verified, Claims Lens, Text Style, Wrap
  Code Lines and the zoom items now sit directly in View.
- **Pause / Resume Watching (MBX-02):** Repository menu item acting on the window's repository (every repository in
  All Repositories); same `repos.setWatching` call as the menu bar panel.
