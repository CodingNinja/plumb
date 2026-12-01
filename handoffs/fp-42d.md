# fp-42d: first run, Understand, Export

Done: FirstRunCoordinator (hooked into AddRepositoryCoordinator's "added" result), window moves to the Repository page
and shows an "Understand <name>" card (climbing document count, then two offers: See What Needs Attention, Save Briefing
as a File…, plus Not Now). Commands repository.understand (Repository menu) and file.export.briefing (File menu, Markdown
writer + save panel) are flipped to m7a with handlers. Strings: FirstRun.xcstrings, cmd.* in Commands.xcstrings.
Small additive edits outside scope: ShellWindowRoot (one modifier line), ShellCommands (two menu items), Commands.xcstrings.
Not done: no tests (PO 2026-11-30); card is not shown in windows other than the one that shows the new repository.
