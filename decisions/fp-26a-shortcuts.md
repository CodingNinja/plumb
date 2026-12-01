# fp-26a: shortcut clashes (2026-11-28)

- Decide Later keeps Shift-Command-L on the proposal review (menu and card).
- The reader's Previous Pin and Next Pin move to Option-Command-Up and Option-Command-Down (they were Shift-Command-L and Command-L). Option-Command-arrows are unused; Xcode and Safari use the same family for previous/next of a kind.
- Command-1..3: on a Today card they choose the decision; the Go menu rows keep Command-1..3 and yield on that screen (settled earlier, Q-12). Go rows stay reachable by the sidebar.
- A registry test builds the chords per screen (proposal review, reader) and fails on any duplicate.
- Shift-Command-C: on the proposal review the card's Copy Patch wins over Edit > Copy for an AI Assistant (the card is the thing on screen), as Command-1..3 do for Go. Test skips only that pair.
