# m7a-04: WindowModel and plumb:// links

Context: APP_DESIGN §4.2, §4.9 leave open how history, All repositories, lens and link qualifiers behave.

Decision:
- History holds whole `WindowRoute` values (repo, scope, destination), so Back also restores repo and scope; re-selecting the current route is not recorded; back stack bounded at 100.
- All repositories: route is normalized to Today at the default branch; other destinations are ignored; the effective sidebar visibility is `.detailOnly` and ⌃⌘S does nothing there.
- Scope is remembered per repository for the window and restored on switching back.
- Lens: per window; `setLens` also writes the per-device default (key `plumb.shell.lens` in the injected suite) that new windows start from. Default "build".
- Links: `@{commit}` is a suffix of the last path segment, `?snapshot=` a query item, anchor the fragment (documents only). Segments are percent-encoded including `@ / & = + ;`. A commit maps to the `.commit` scope in the link's route; snapshot stays on the link. Proposal links have no repository, so they route to All repositories Today. Malformed links return nil and log with os.Logger.
- Extra `Restoration` Codable value carries history and view state; the scene value stays `WindowRoute`.

Why: keeps the model pure and testable; links round-trip losslessly.

Revisit if: a proposal needs its own destination, or the spec defines snapshot semantics.
