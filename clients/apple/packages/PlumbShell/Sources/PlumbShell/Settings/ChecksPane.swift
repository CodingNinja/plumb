import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

extension ShellText {
    /// The table of `Resources/Checks.xcstrings` (Settings, Checks).
    static let checksTable = "Checks"

    static func checks(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: checksTable)
    }
}

/// Words for the pane, as strings so rows, tooltips and VoiceOver say the same thing.
enum ChecksWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.checks(key))
    }

    /// "How Plumb knows" for a check: the words Findings uses, so a finding's "Why?" and this pane agree.
    static func basis(_ basis: Basis) -> String { FindingsWords.basis(basis) }

    static func basisHelp(_ basis: Basis) -> String {
        switch basis {
        case .observed: string("checks.basis.observed.help")
        case .inferred: string("checks.basis.inferred.help")
        default: string("checks.basis.other.help")
        }
    }

    static func urgency(_ severity: Severity) -> String {
        string("checks.rule.urgency \(FindingsWords.severity(severity))")
    }

    static func knows(_ basis: Basis) -> String {
        string("checks.rule.knows \(FindingsWords.basis(basis))")
    }

    /// "Reads English documents only"; nil for a check that reads every language.
    static func languages(_ codes: [String]?) -> String? {
        guard let codes, !codes.isEmpty else { return nil }
        let names = codes.map { Locale.current.localizedString(forLanguageCode: $0) ?? $0 }
        return string("checks.rule.languages \(names.formatted(.list(type: .and)))")
    }

    /// The row as VoiceOver reads it: what it is, whether it is turned off, what it looks for, how urgent
    /// and how Plumb knows.
    static func spoken(_ rule: CatalogRule, isOff: Bool = false) -> String {
        let state = isOff ? string("checks.rule.off") : nil
        return [rule.label, state, rule.description, urgency(rule.defaultSeverity), knows(rule.basis), languages(rule.languages)]
            .compactMap(\.self).joined(separator: ". ")
    }

    /// The switch's VoiceOver label: "Check for Link to a missing file"; its value says on or off.
    static func switchLabel(_ rule: CatalogRule) -> String { string("checks.switch.label \(rule.label)") }

    static func switchValue(on: Bool) -> String { string(on ? "checks.switch.on" : "checks.switch.off") }

    static func switchHelp(_ rule: CatalogRule, isOff: Bool) -> String {
        isOff ? string("checks.switch.help.turnOn \(rule.label)") : string("checks.switch.help.turnOff \(rule.label)")
    }

    static func spokenHint(_ rule: CatalogRule) -> String {
        "\(FindingsWords.severityHelp(rule.defaultSeverity)) \(basisHelp(rule.basis))"
    }
}

/// Settings, Checks: the packs of checks Plumb has installed on the left and the checks in the selected pack on the
/// right (the model is Safari's Extensions pane). Each check says what it looks for, how urgent its findings start out
/// and how Plumb knows. A finding's "Show the check behind this" opens it with that check selected.
struct ChecksPane: View {
    @Bindable var model: ChecksCatalogueModel
    @AppStorage(ChecksSelection.packKey) private var packID = ""
    @AppStorage(ChecksSelection.ruleKey) private var ruleID = ""

    static let height: CGFloat = 520

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(ShellText.checks("checks.loading"))
            case .needsRestart:
                StateView.empty(
                    symbol: "arrow.clockwise", title: ShellText.checks("checks.restart.title"), message: ShellText.checks("checks.restart.message"),
                    action: StateAction(title: ShellText.checks("checks.restart.retry"), help: ShellText.checks("checks.restart.retry.help"), perform: model.reload)
                )
            case let .failed(error):
                StateView.failure(error, title: ShellText.checks("checks.failed.title"), retry: model.reload)
            case let .loaded(packs):
                if packs.isEmpty {
                    StateView.empty(
                        symbol: "checklist", title: ShellText.checks("checks.empty.title"), message: ShellText.checks("checks.empty.message"),
                        action: StateAction(title: ShellText.checks("checks.empty.retry"), help: ShellText.checks("checks.empty.retry.help"), perform: model.reload)
                    )
                } else {
                    loaded(packs)
                }
            }
        }
        .frame(width: SettingsPaneView.width, height: Self.height)
        .background(Color(nsColor: .windowBackgroundColor))
        .task { model.loadIfNeeded() }
    }

    private func loaded(_ packs: [RulePack]) -> some View {
        let shown = model.pack(id: packID.isEmpty ? nil : packID, containing: ruleID.isEmpty ? nil : ruleID)
        return HStack(spacing: 0) {
            PackList(packs: packs, selection: Binding(get: { shown?.id }, set: { packID = $0 ?? "" }))
                .frame(width: 210)
            Divider()
            if let shown {
                PackRules(model: model, pack: shown, selection: Binding(get: { ruleID.isEmpty ? nil : ruleID }, set: { ruleID = $0 ?? "" }))
            }
        }
    }
}

/// The packs, one row each: its name and how many checks it holds.
private struct PackList: View {
    let packs: [RulePack]
    @Binding var selection: String?

    var body: some View {
        List(selection: $selection) {
            ForEach(packs, id: \.id) { pack in
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: pack.title)
                    Text(ShellText.checks("checks.list.count \(pack.rules.count)"))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                .tag(pack.id)
                .help(Text(verbatim: pack.summary))
                .accessibilityElement(children: .combine)
                .accessibilityHint(Text(verbatim: pack.summary))
            }
        }
        .listStyle(.sidebar)
        .accessibilityLabel(Text(ShellText.checks("checks.list.label")))
    }
}

/// The selected pack: what it is, then its checks grouped by the kind of problem they find.
private struct PackRules: View {
    let model: ChecksCatalogueModel
    let pack: RulePack
    @Binding var selection: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: pack.title).font(.title2.weight(.semibold)).accessibilityAddTraits(.isHeader)
                Text(verbatim: pack.summary).font(.callout).foregroundStyle(.secondary)
                Text(ShellText.checks("checks.intro")).font(.callout).foregroundStyle(.secondary)
                if let problem = model.switchProblem {
                    Text(problem.copy).font(.callout).foregroundStyle(.secondary)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            .padding([.horizontal, .top], 16)
            .padding(.bottom, 8)
            if pack.rules.isEmpty {
                StateView.empty(symbol: "checklist", title: ShellText.checks("checks.pack.empty"))
            } else {
                list
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var list: some View {
        ScrollViewReader { proxy in
            List(selection: $selection) {
                ForEach(ChecksGroup.groups(of: pack)) { group in
                    Section {
                        ForEach(group.rules, id: \.ruleID) { rule in
                            CheckRow(model: model, rule: rule).tag(rule.ruleID).id(rule.ruleID)
                        }
                    } header: {
                        Text(verbatim: FindingsWords.category(group.category))
                    }
                }
            }
            .accessibilityLabel(Text(ShellText.checks("checks.rules.label \(pack.title)")))
            .onAppear { reveal(proxy) }
            .onChange(of: selection) { reveal(proxy) }
            .onChange(of: pack.id) { reveal(proxy) }
        }
    }

    /// Scrolls to the selected check, when the pack has it (a finding asked for it).
    private func reveal(_ proxy: ScrollViewProxy) {
        guard let selection, pack.rules.contains(where: { $0.ruleID == selection }) else { return }
        proxy.scrollTo(selection, anchor: .center)
    }
}

/// One check: its name, what it looks for, and under that, in words, how urgent it starts and how Plumb knows. A
/// switch on the right turns it off (Safari's Extensions pane is the model), whatever the check finds; the switch is
/// dimmed only while the setting loads, when it is fixed by policy or when Plumb needs a restart, and says why.
private struct CheckRow: View {
    let model: ChecksCatalogueModel
    let rule: CatalogRule

    private var isOff: Bool { model.isOff(rule) }
    private var lockedReason: String? { model.switchLockedReason(rule) }

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            details
            Spacer(minLength: 8)
            Toggle(isOn: Binding(get: { !isOff }, set: { model.setOn($0, for: rule) })) {
                Text(verbatim: ChecksWords.switchLabel(rule))
            }
            .toggleStyle(.switch)
            .labelsHidden()
            .disabled(lockedReason != nil)
            .help(Text(verbatim: lockedReason ?? ChecksWords.switchHelp(rule, isOff: isOff)))
            .accessibilityLabel(Text(verbatim: ChecksWords.switchLabel(rule)))
            .accessibilityValue(Text(verbatim: ChecksWords.switchValue(on: !isOff)))
            .accessibilityHint(Text(verbatim: lockedReason ?? ChecksWords.switchHelp(rule, isOff: isOff)))
        }
    }

    private var details: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(verbatim: rule.label).font(.body.weight(.medium))
            Text(verbatim: rule.description)
                .font(.callout)
                .foregroundStyle(.secondary)
            HStack(spacing: 6) {
                if isOff {
                    Text(ShellText.checks("checks.rule.off"))
                        .fontWeight(.semibold)
                        .help(Text(ShellText.checks("checks.rule.off.help")))
                    Text(verbatim: "·").accessibilityHidden(true)
                }
                Text(verbatim: ChecksWords.urgency(rule.defaultSeverity))
                    .help(Text(verbatim: FindingsWords.severityHelp(rule.defaultSeverity)))
                Text(verbatim: "·").accessibilityHidden(true)
                Text(verbatim: ChecksWords.knows(rule.basis))
                    .help(Text(verbatim: ChecksWords.basisHelp(rule.basis)))
                if let languages = ChecksWords.languages(rule.languages) {
                    Text(verbatim: "·").accessibilityHidden(true)
                    Text(verbatim: languages)
                }
            }
            .font(.footnote)
            .foregroundStyle(.secondary)
        }
        .padding(.vertical, 3)
        .fixedSize(horizontal: false, vertical: true)
        .opacity(isOff ? 0.7 : 1)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: ChecksWords.spoken(rule, isOff: isOff)))
        .accessibilityHint(Text(verbatim: ChecksWords.spokenHint(rule)))
    }
}
