import PlumbClient
import SwiftUI

/// Privacy for one repository (M-5): Confidential, what agents may do, AI on this Mac, link checking, remote
/// pictures and private mode. Each switch is the service's own setting (read and written with its revision through
/// `RepositoriesModel`); Confidential is the repository's own flag. A switch the service doesn't have is left out.
struct RepositoryPrivacySection: View {
    @Bindable var model: RepositoriesModel
    let row: RepoRow

    private enum Keys {
        static let links = "privacy.link_checking"
        static let images = "privacy.remote_images"
        static let privateMode = "privacy.private_mode"
        static let agents = "agents.access"
        static let onDevice = "ai.on_device_only"
    }

    private var id: String { row.repoID }
    private var confidential: Bool { row.confidential ?? false }

    var body: some View {
        Section {
            Toggle(isOn: Binding(
                get: { confidential },
                set: { on in Task { await model.setConfidential(id, on) } }
            )) {
                Text(ShellText.repositories("repos.privacy.confidential"))
                Text(ShellText.repositories(confidential ? "repos.privacy.confidential.about.on" : "repos.privacy.confidential.about.off"))
            }
            .disabled(!model.canManage)
            .help(Text(ShellText.repositories(model.canManage ? "repos.privacy.confidential.help" : "repos.privacy.confidential.help.disabled")))

            if model.value(Keys.agents, repoID: id) != nil {
                RepositorySettingRow(model: model, key: Keys.agents, repoID: id) {
                    Picker(selection: Binding(
                        get: { model.string(Keys.agents, repoID: id) },
                        set: { value in Task { await model.set(Keys.agents, to: SettingData(kind: .enum, string: value), repoID: id) } }
                    )) {
                        Text(ShellText.repositories("repos.privacy.agents.readPropose")).tag("read_propose")
                        Text(ShellText.repositories("repos.privacy.agents.readOnly")).tag("read_only")
                        Text(ShellText.repositories("repos.privacy.agents.hidden")).tag("hidden")
                    } label: {
                        Text(ShellText.repositories("repos.privacy.agents"))
                        Text(ShellText.repositories("repos.privacy.agents.about"))
                    }
                }
            }
            toggle(Keys.onDevice, "repos.privacy.onDevice", "repos.privacy.onDevice.about")
            toggle(Keys.links, "repos.privacy.links", "repos.privacy.links.about")
            toggle(Keys.images, "repos.privacy.images", "repos.privacy.images.about")
            toggle(Keys.privateMode, "repos.privacy.private", "repos.privacy.private.about")
        } header: {
            Text(ShellText.repositories("repos.section.privacy"))
        }
    }

    @ViewBuilder private func toggle(_ key: String, _ title: String.LocalizationValue, _ about: String.LocalizationValue) -> some View {
        if model.value(key, repoID: id) != nil {
            RepositorySettingRow(model: model, key: key, repoID: id) {
                Toggle(isOn: Binding(
                    get: { model.value(key, repoID: id)?.value.bool ?? false },
                    set: { on in Task { await model.set(key, to: SettingData(kind: .bool, bool: on), repoID: id) } }
                )) {
                    Text(ShellText.repositories(title))
                    Text(ShellText.repositories(about))
                }
            }
        }
    }
}
