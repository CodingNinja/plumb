# fp-26b: every menu item is in the command registry (2026-11-30)

- New registry entries (owner m7a, `needs: .screen`) for the items a page's own view draws: Edit > Change Icon…, View > Show Mark Key (⌥⌘K) and Help > Show Mark Key, Documents' As Cards/List/Folders (⌥⌘1–3), Needs a look, Group by, Sort by, Show summary, Systems' As Gallery/Map/List (⌥⌘1–3), View > Category, Stack Replaced Decisions, Use Profile Default, Folder Show as Overview/Files, and a new Proposal menu (Apply Change/Accept, Reject…, Decide Later).
- Go > Recent changes and the other sidebar rows are the numbered `go.rowN` entries (titled by the lens). Rebuild Saved Results… and Copy for an AI Assistant are the plain-word titles of `repository.rebuildIndex` and `edit.copyForAI`.
- New `CommandScreen`: the same key may belong to two pages (⌥⌘1 is Cards on Documents, Gallery on Systems, Rendered in the reader). Clash tests now compare per screen; the Keyboard Shortcuts window names the page beside such a row.
- Proposal menu is drawn from the registry (title and key). The other pages' menu views (Library, Knowledge, MarkKey, Folder, Profile) are outside this ticket's scope and still carry their own title and key; a test lists every id they draw. Wiring them to read the registry is a follow-up.
- The UI-test dump now carries `screen`, `plainTitle` (the plain wording), `markAsTitle` and every chord.
