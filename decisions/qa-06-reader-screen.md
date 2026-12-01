# qa-06: reader screen decisions

PO decisions the lead took by convention (PO may overrule):

- **Spinner after about 150 ms.** `ReaderLoadingView` shows the sentence ("Loading...") at once and a small spinner only once a load takes longer than 150 ms. Spec delta: APP_DESIGN 4.5.24 says "never a spinner"; Apple's apps show one for waits you can feel.
- **Failed states are a full-pane centred view.** `ReaderUnavailableView` (a `ContentUnavailableView`: title, one sentence, Try Again, and "Open in Editor" where the host has it) replaces the pane when there is nothing to read; the slim banner stays for a page already on screen and gets Try Again too. Source and Changes use the same view.
- **Undo for judgments goes through the window's UndoManager**, not a custom menu item. Every judgment (Still true / It's wrong now / Describes an earlier version, Verify, Record as refuted) registers one Undo step named for it (Edit > "Undo Judgment" / "Undo Verify" / "Undo Record as Refuted"). The step is removed when plumbd's `undo_until` passes, so the menu never offers an undo that would be refused. There is no Redo (the daemon undoes once). This is how Mail and Notes do it, and needs no change to the menu code.
- **The inspector's fifth tab is "Verification"** (the enum case stays `lock`, it is internal). One name for one concept: "Links" everywhere (not "Connections").
- **Link tiers in plain words:** direct = "written in the text", structural = "from the project's layout", semantic = "by similar meaning".
- **The "AI is off" footnote moved** from under every document into the inspector's About and Findings tabs.
- **Verify sheet:** no "(HEAD)", "sig/body" or commit on the page. "Technical details" is a closed disclosure with the commit and hashes. Button is "Verify". Dependency rows are real checkboxes.
- **Record as refuted sheet:** the claim shows read-only as one sentence; About / Relationship / Value live behind "Edit details"; the reason field has focus on open; the button is "Record".
- **Source mode loads the rest of the file in the background** after the first page, so Find means the whole file (SRC-03). Rendered mode already fetches all pages in the background.
