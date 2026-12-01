# qa-12b: drop a folder, and which window shows it

- Window rule (AddRepositoryWindowRule, pure): from a window: empty -> that window, else a new window. From the menu bar,
  Dock menu or Dock drop: reuse an empty window if one is open, else a new window. "Empty" = Plumb knows no repository
  (`MenuBarModel.isEmpty`): the welcome pane, or All repositories with nothing in it. An empty window refreshes itself
  when the repository appears, so "reuse" just brings it forward (selecting it too when the caller has a window).
  This replaces qa-12's "always select in the caller's window".
- Drop: only folders. Any non-folder item (file, web address, a mix) refuses the whole drop; the pointer shows the system
  not-allowed cursor (DropProposal .forbidden, decided from the drag pasteboard, which is readable during the drag).
- Several folders: added in turn, only the first opens; the rest appear in the switcher. A failure in the middle shows the
  usual sheet; Cancel skips that folder and the rest carry on. Drops during an add join it.
- Dock drop arrives as a file URL through SwiftUI's `onOpenURL` (ShellAppModel.handleURL), not `application(_:open:)`:
  implementing the delegate method can stop SwiftUI delivering `plumb://` links to onOpenURL. Folders from the Dock are
  collected for 200 ms so a multi-folder drop is one add, one window. Not tried by hand: a Dock drop with NO window open.
- Info.plist: mac/Resources/Info.plist (CFBundleDocumentTypes public.folder, Viewer, LSHandlerRank Alternate: Plumb accepts
  folders but never becomes the folder app), merged with the generated keys via INFOPLIST_FILE + GENERATE_INFOPLIST_FILE.
