import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI
import UniformTypeIdentifiers

/// Settings › Annotations (an-07): where the person's judgments live, sharing them with a team, the rules and
/// corrections they have recorded, judgments waiting for their document, and moving them to another Mac.
struct AnnotationsSettingsPane: View {
    @State private var model: AnnotationsSettingsModel
    @State private var showAllRules = false
    @State private var showAllRefutations = false

    /// Without a model (a preview, or a host that gives none) the pane says Plumb can't be reached.
    init(model: AnnotationsSettingsModel? = nil) {
        _model = State(initialValue: model ?? AnnotationsSettingsModel(backend: nil))
    }

    private static let listLimit = 6

    var body: some View {
        Form {
            switch model.phase {
            case .loading:
                Section { Loading(text: ShellText.annotations("ann.loading")) }
            case let .failed(error):
                Section { Problem(error: error, what: ShellText.annotations("ann.failed.title")) { model.load() } }
            case .noRepositories:
                Section {
                    Label { Text(ShellText.annotations("ann.noRepos")) } icon: { Image(systemName: "folder.badge.plus") }
                        .foregroundStyle(.secondary)
                }
                moveToAnotherMac
            case .ready:
                repositoryPicker
                whereTheyLive
                shareWithTeam
                rules
                refutations
                waiting
                moveToAnotherMac
            }
        }
        .formStyle(.grouped)
        .frame(width: SettingsPaneView.width)
        .settingsPaneHeight()
        .task { model.load() }
        .sheet(isPresented: Binding(get: { model.exportSheet != nil }, set: { if !$0 { model.closeExport() } })) {
            AnnotationsExportSheet(model: model)
        }
        .alert(revokeTitle, isPresented: Binding(get: { model.revocation != nil && !isRevoking }, set: { if !$0 { model.cancelRevoke() } }), presenting: model.revocation) { revocation in
            if case .failed = revocation {
                Button(role: .destructive) { model.revoke() } label: { Text(ShellText.annotations("ann.tryAgain")) }
            } else {
                Button(role: .destructive) { model.revoke() } label: { Text(ShellText.annotations("ann.revoke")) }
            }
            Button(role: .cancel) { model.cancelRevoke() } label: { Text(ShellText.annotations("ann.cancel")) }
                .keyboardShortcut(.defaultAction)
        } message: { revocation in
            if case let .failed(_, error) = revocation {
                Text(ShellText.annotations("ann.revoke.failed \(String(localized: error.copy))"))
            } else {
                switch revocation.item {
                case .rule: Text(ShellText.annotations("ann.revoke.rule.message"))
                case .refutation: Text(ShellText.annotations("ann.revoke.refutation.message"))
                }
            }
        }
    }

    private var isRevoking: Bool {
        if case .revoking = model.revocation { true } else { false }
    }

    private var revokeTitle: LocalizedStringResource {
        switch model.revocation?.item {
        case .rule: ShellText.annotations("ann.revoke.rule.title")
        case .refutation: ShellText.annotations("ann.revoke.refutation.title")
        case nil: ShellText.annotations("ann.revoke")
        }
    }

    // MARK: Repository

    @ViewBuilder private var repositoryPicker: some View {
        if model.repos.count > 1 {
            Section {
                Picker(selection: Binding(get: { model.selection ?? "" }, set: { model.select($0) })) {
                    ForEach(model.repos, id: \.repoID) { Text($0.name).tag($0.repoID) }
                } label: {
                    Text(ShellText.annotations("ann.repo"))
                }
                .help(AnnotationsWords.string("ann.repo.help"))
            } footer: {
                Text(ShellText.annotations("ann.repo.about"))
            }
        }
    }

    // MARK: Where your judgments live

    private var whereTheyLive: some View {
        Section {
            if let status = model.status {
                LabeledContent {
                    HStack(spacing: 6) {
                        Text(status.ledgerPath).lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                        Button { showInFinder(status.ledgerPath) } label: { Text(ShellText.annotations("ann.showInFinder")) }
                            .help(AnnotationsWords.string("ann.showInFinder.help"))
                    }
                } label: {
                    Text(ShellText.annotations("ann.ledger.where"))
                }
                .help(AnnotationsWords.string("ann.ledger.where.help"))
                LabeledContent {
                    Text(AnnotationsWords.size(status.ledgerBytes))
                } label: {
                    Text(ShellText.annotations("ann.ledger.size"))
                }
                .help(AnnotationsWords.string("ann.ledger.size.help"))
                countsRow
            } else if let problem = model.statusProblem {
                Problem(error: problem, what: ShellText.annotations("ann.status.failed")) { model.load() }
            } else {
                Loading(text: ShellText.annotations("ann.status.loading"))
            }
        } header: {
            Text(ShellText.annotations("ann.section.where"))
        } footer: {
            Text(ShellText.annotations("ann.section.where.about", plain: "ann.plain.section.where.about"))
        }
    }

    @ViewBuilder private var countsRow: some View {
        if let counts = model.counts {
            let summary = AnnotationsWords.counts(counts)
            LabeledContent {
                Text(model.total == 0 ? AnnotationsWords.string("ann.counts.none") : summary)
                    .multilineTextAlignment(.trailing)
                    .foregroundStyle(model.total == 0 ? .secondary : .primary)
            } label: {
                Text(ShellText.annotations("ann.counts.label \(model.selected?.name ?? "")"))
            }
            .help(AnnotationsWords.string("ann.counts.help"))
            .accessibilityElement(children: .combine)
        }
    }

    // MARK: Share with your team

    private var shareWithTeam: some View {
        Section {
            if let status = model.status {
                Text(shareStatus(status)).foregroundStyle(.secondary)
                HStack {
                    Spacer()
                    Button { model.beginExport() } label: { Text(ShellText.annotations("ann.export.button")) }
                        .help(AnnotationsWords.string("ann.export.button.help"))
                        .accessibilityHint(AnnotationsWords.string("ann.export.button.help"))
                }
            } else if model.statusProblem == nil {
                Loading(text: ShellText.annotations("ann.status.loading"))
            }
        } header: {
            Text(ShellText.annotations("ann.section.share"))
        } footer: {
            Text(ShellText.annotations("ann.section.share.about"))
        }
    }

    private func shareStatus(_ status: AnnotationsStatusResult) -> String {
        let file = status.repoFile
        if !file.exists { return AnnotationsWords.string("ann.share.noFile \(file.path)") }
        var text = AnnotationsWords.string("ann.share.hasFile \(file.path) \(Int(file.entries))")
        if file.overriddenByLedger > 0 {
            text += " " + AnnotationsWords.string("ann.share.overridden \(Int(file.overriddenByLedger))")
        }
        return text
    }

    // MARK: Rules and refutations

    private var rules: some View {
        Section {
            switch model.annotations {
            case .loading:
                Loading(text: ShellText.annotations("ann.list.loading"))
            case let .failed(error):
                Problem(error: error, what: ShellText.annotations("ann.list.failed")) { model.load() }
            case let .ready(list):
                if list.rules.isEmpty {
                    Text(ShellText.annotations("ann.rules.empty")).foregroundStyle(.secondary)
                }
                ForEach(shown(list.rules, all: showAllRules), id: \.id) { rule in
                    RuleRow(rule: rule, busy: isBusy(rule.id)) { model.askRevoke(.rule(rule)) }
                }
                showMore(count: list.rules.count, all: $showAllRules)
            }
        } header: {
            Text(ShellText.annotations("ann.section.rules"))
        } footer: {
            Text(ShellText.annotations("ann.section.rules.about"))
        }
    }

    private var refutations: some View {
        Section {
            switch model.annotations {
            case .loading, .failed:
                // The rules section above already says why there is nothing to show.
                Text(ShellText.annotations("ann.refutations.unavailable")).foregroundStyle(.secondary)
            case let .ready(list):
                if list.refutations.isEmpty {
                    Text(ShellText.annotations("ann.refutations.empty")).foregroundStyle(.secondary)
                }
                ForEach(shown(list.refutations, all: showAllRefutations), id: \.id) { row in
                    RefutationRowView(row: row, busy: isBusy(row.id)) { model.askRevoke(.refutation(row)) }
                }
                showMore(count: list.refutations.count, all: $showAllRefutations)
            }
        } header: {
            Text(ShellText.annotations("ann.section.refutations"))
        } footer: {
            Text(ShellText.annotations("ann.section.refutations.about"))
        }
    }

    private func isBusy(_ id: String) -> Bool {
        if case let .revoking(item) = model.revocation { item.id == id } else { false }
    }

    private func shown<T>(_ rows: [T], all: Bool) -> [T] {
        all ? rows : Array(rows.prefix(Self.listLimit))
    }

    @ViewBuilder private func showMore(count: Int, all: Binding<Bool>) -> some View {
        if count > Self.listLimit {
            Button { all.wrappedValue.toggle() } label: {
                Text(all.wrappedValue
                    ? ShellText.annotations("ann.showFewer")
                    : ShellText.annotations("ann.showAll \(count)"))
            }
            .buttonStyle(.link)
        }
    }

    // MARK: Waiting for their document

    private var waiting: some View {
        Section {
            if let status = model.status {
                if status.waiting.isEmpty {
                    Text(ShellText.annotations("ann.waiting.empty")).foregroundStyle(.secondary)
                }
                ForEach(status.waiting, id: \.docPath) { item in
                    WaitingRow(item: item)
                }
            } else if model.statusProblem == nil {
                Loading(text: ShellText.annotations("ann.status.loading"))
            }
        } header: {
            Text(ShellText.annotations("ann.section.waiting"))
        } footer: {
            Text(ShellText.annotations("ann.section.waiting.about"))
        }
    }

    // MARK: Move to another Mac

    private var moveToAnotherMac: some View {
        Section {
            HStack {
                Button { chooseExportFile() } label: { Text(ShellText.annotations("ann.ledger.export")) }
                    .help(AnnotationsWords.string("ann.ledger.export.help"))
                Button { chooseImportFile() } label: { Text(ShellText.annotations("ann.ledger.import")) }
                    .help(AnnotationsWords.string("ann.ledger.import.help"))
                Spacer()
            }
            .disabled(isLedgerBusy)
            LedgerStatus(model: model)
        } header: {
            Text(ShellText.annotations("ann.section.move"))
        } footer: {
            Text(ShellText.annotations("ann.section.move.about"))
        }
    }

    private var isLedgerBusy: Bool {
        switch model.ledger {
        case .exporting, .checking, .importing: true
        default: false
        }
    }

    private func chooseExportFile() {
        let panel = NSSavePanel()
        panel.title = AnnotationsWords.string("ann.ledger.export.panel")
        panel.message = AnnotationsWords.string("ann.ledger.export.panel.message")
        panel.nameFieldStringValue = AnnotationsWords.string("ann.ledger.export.filename")
        panel.allowedContentTypes = [Self.ledgerType]
        panel.canCreateDirectories = true
        guard panel.runModal() == .OK, let url = panel.url else { return }
        model.exportLedger(to: url.path)
    }

    private func chooseImportFile() {
        let panel = NSOpenPanel()
        panel.title = AnnotationsWords.string("ann.ledger.import.panel")
        panel.message = AnnotationsWords.string("ann.ledger.import.panel.message")
        panel.allowedContentTypes = [Self.ledgerType]
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        guard panel.runModal() == .OK, let url = panel.url else { return }
        model.checkImport(of: url.path)
    }

    /// A JSON Lines file.
    private static let ledgerType = UTType(filenameExtension: "jsonl") ?? .json

    private func showInFinder(_ path: String) {
        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
    }
}
