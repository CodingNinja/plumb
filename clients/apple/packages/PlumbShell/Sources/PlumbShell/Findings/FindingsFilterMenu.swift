import PlumbClient
import PlumbDesign
import SwiftUI

/// The Filter button of the Findings header (APP_DESIGN 4.5.15): state, urgency, how it is known and type, in one native
/// menu, with "Clear Filters" at the bottom. The lenses are the capsules below the title; these narrow the list further.
/// The search is the window toolbar's (⌘F, b2-34). The daemon narrows state and urgency; type, basis and search narrow
/// what is loaded.
struct FindingsFilterMenu: View {
    @Bindable var model: FindingsModel

    var body: some View {
        Menu {
            stateMenu
            severityMenu
            basisMenu
            typeMenu
            Divider()
            Button { model.clearFilters() } label: { Text(ShellText.findings("findings.filter.clear")) }
                .disabled(!model.hasFilters)
        } label: {
            Label {
                Text(ShellText.findings("findings.filter.label"))
            } icon: {
                Image(systemName: model.hasFilters ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease.circle")
            }
        }
        .menuIndicator(.hidden)
        .help(Text(ShellText.findings(model.hasFilters ? "findings.filter.help.on" : "findings.filter.help")))
    }

    // MARK: Menus

    private var basisMenu: some View {
        Menu {
            Picker(selection: $model.basis) {
                Text(ShellText.findings("findings.filter.basis.any")).tag(WireBasis?.none)
                ForEach(model.presentBases, id: \.self) { basis in Text(verbatim: FindingsWords.basis(basis)).tag(WireBasis?.some(basis)) }
            } label: { EmptyView() }
                .pickerStyle(.inline).labelsHidden()
        } label: {
            Text(ShellText.findings("findings.filter.basis \(model.basis.map { FindingsWords.basis($0) } ?? String(localized: ShellText.findings("findings.filter.basis.any")))"))
        }
                .help(Text(ShellText.findings("findings.filter.basis.help")))
    }

    private var typeMenu: some View {
        Menu {
            Picker(selection: $model.category) {
                Text(ShellText.findings("findings.filter.type.any")).tag(FindingCategory?.none)
                ForEach(model.presentCategories, id: \.self) { category in
                    Text(verbatim: FindingsWords.category(category)).tag(FindingCategory?.some(category))
                }
            } label: { EmptyView() }
                .pickerStyle(.inline).labelsHidden()
        } label: {
            Text(ShellText.findings("findings.filter.type \(model.category.map { FindingsWords.category($0) } ?? String(localized: ShellText.findings("findings.filter.type.any")))"))
        }
            }

    private var stateMenu: some View {
        Menu {
            ForEach(FindingsStateChoice.allCases) { choice in
                Toggle(isOn: Binding(
                    get: { model.stateChoices.contains(choice) },
                    set: { on in
                        if on { model.stateChoices.insert(choice) } else { model.stateChoices.remove(choice) }
                    }
                )) {
                    if let label = model.feed.counts.flatMap({ choice.countLabel(in: $0) }) {
                        Text(verbatim: label)
                    } else {
                        Text(verbatim: choice.title)
                    }
                }
            }
        } label: {
            Text(ShellText.findings("findings.filter.state \(stateSummary)"))
        }
                .help(Text(ShellText.findings("findings.filter.state.help", plain: "findings.plain.filter.state.help")))
    }

    private var stateSummary: String {
        let chosen = FindingsStateChoice.allCases.filter { model.stateChoices.contains($0) }
        guard let first = chosen.first else { return "" }
        return chosen.count == 1 ? first.title : "\(first.title) +\(chosen.count - 1)"
    }

    private var severityMenu: some View {
        Menu {
            ForEach(WireSeverity.allKnown, id: \.self) { severity in
                Toggle(isOn: Binding(
                    get: { model.severities.contains(severity) },
                    set: { on in
                        if on { model.severities.insert(severity) } else { model.severities.remove(severity) }
                    }
                )) { Text(verbatim: FindingsWords.severity(severity)) }
            }
            Divider()
            Button { model.severities = [] } label: { Text(ShellText.findings("findings.filter.severity.all")) }
                .disabled(model.severities.isEmpty)
        } label: {
            Text(ShellText.findings("findings.filter.severity \(severitySummary)"))
        }
                .help(Text(ShellText.findings("findings.filter.severity.help", plain: "findings.plain.filter.severity.help")))
    }

    private var severitySummary: String {
        let chosen = WireSeverity.allKnown.filter { model.severities.contains($0) }
        guard let first = chosen.first else { return String(localized: ShellText.findings("findings.filter.severity.any")) }
        return chosen.count == 1 ? FindingsWords.severity(first) : "\(FindingsWords.severity(first)) +\(chosen.count - 1)"
    }
}
