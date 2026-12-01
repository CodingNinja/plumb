# qa-09: menu bar extra, what changed and why

Follows Apple's own status panels (Control Centre, Wi-Fi, Battery, Time Machine): a switch in the panel, a gear menu with
Settings and Quit, plain words, and a row you can arrow to is visibly selected.

- **Watching is a switch** (MBX-04). `Toggle("Watching")` with the switch style, so the label is the state and the control
  is the action. Its tooltip says what flipping it does.
- **Gear menu** (MBX-02): Settings..., Pause or Resume Watching, Quit Plumb. Settings opens the app's Settings window
  (`openSettings`, after bringing Plumb forward). The gear has a tooltip and the VoiceOver label "More".
- **Show in menu bar** (MBX-02): the extra's `isInserted` was already bound to the setting (one-way, lead-109). Unchanged.
  Pause in the Repository menu and the Dock menu belong to qa-01.
- **No repositories** (MBX-01): "Plumb isn't watching any repositories yet." with a sentence and "Add a repository...".
  The button is OFF until the host passes `addRepository` (qa-12 builds adding a repository); its tooltip says so.
  Offline was already done by pp-14.
- **Selection** (MBX-03): the highlighted row uses the system accent colour (HIG), carries the selected trait for VoiceOver,
  and the selection is announced as the arrow keys move it. The panel keeps its one focus target for the arrow keys;
  the buttons stay reachable by Tab when Full Keyboard Access is on, as in any Mac window.
- **Lost access** (MBX-05): says what to check ("Check that the folder is still there, or reconnect its disk.") and offers
  Show in Finder. If the folder is gone it shows the nearest folder that exists. A real Locate needs a protocol op
  plumb.v1 lacks, so none is offered.
- **Plain words and tokens** (MBX-06): "broken links", not "broken refs". Padding and radii use `DS.Space` and
  `DS.Radius`.

Spec delta (APP_DESIGN 4.10, for the lead to record): the header has a gear menu and a switch instead of a pause icon
button; the empty state offers "Add a repository..."; a lost-access row has Show in Finder.
