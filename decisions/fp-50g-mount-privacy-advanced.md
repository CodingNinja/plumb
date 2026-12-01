# fp-50g: Privacy and Advanced panes mounted; their planned text retired

- Settings › Privacy shows PrivacySettingsPane (fp-50e); Settings › Advanced shows AdvancedSettingsPane (fp-50f).
- Both are `hasControls` true, and their "Coming in a later version" sections are empty.
- Privacy's Spotlight, diagnostics and update rows are not shown: PrivacySettingsPane has no sections for them yet
  (its file says release tickets add them as sections there). Advanced's four rows are all covered by its pane.
- Default: the panes take the app's backend through `SettingsView(environment:)`; no new strings were added.
