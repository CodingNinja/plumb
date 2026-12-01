# fp-50g handoff

**Done:** Privacy and Advanced panes are mounted in the Settings window (SettingsView / SettingsPaneView), with
`hasControls` true and their planned-section text removed. Swift package builds with no warnings.

**Not done / why:**
- Privacy's Spotlight, diagnostics and update rows are not shown until release tickets add them to
  PrivacySettingsPane (no tests or screenshots, per PO).
- Advanced has no restart-service call, so after a reset the sheet offers Quit Plumb (from fp-50f).
- The old "settings.privacy.*" and "settings.advanced.*" strings remain in Settings.xcstrings (unused now; left as is).
