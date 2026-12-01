import SwiftUI

/// Settings › Privacy: what has left this Mac, and deleting the activity record. The other privacy rows
/// (Spotlight, diagnostics, update checks) are added as sections here when their features exist.
/// fp-50g mounts this view in the Settings window.
public struct PrivacySettingsPane: View {
    @State private var model: PrivacySettingsModel

    public init(environment: ShellEnvironment? = nil) {
        _model = State(initialValue: PrivacySettingsModel(backend: environment?.backend))
    }

    public var body: some View {
        Form {
            PrivacySentSection(model: model)
            PrivacyActivitySection(model: model)
        }
        .formStyle(.grouped)
        .frame(width: SettingsPaneView.width)
        .frame(minHeight: 420)
        .task { model.reload() }
    }
}
