import PlumbClient
import PlumbDesign
import SwiftUI

/// "Why did it say no?" (APP_DESIGN 4.5.11): paste an agent's refusal and see where it most likely comes from, whether
/// that is still true, and what to do about it. One sheet over the window: the paste field and its two pickers on top,
/// the report below. Everything the person can do is a button with a keyboard shortcut or a menu item.
struct RefusalReportSheet: View {
    @Bindable var model: RefusalReportModel
    let close: () -> Void
    @Environment(\.undoManager) private var undoManager
    @FocusState private var pasteFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            Form {
                inputSection
                switch model.phase {
                case .idle:
                    emptySection
                case .analysing:
                    analysingSection
                case let .result(result):
                    ResultSections(model: model, result: result)
                case .offline:
                    stateSection(
                        symbol: "wifi.slash", title: "refusal.offline.title", body: "refusal.offline.body", retry: true
                    )
                case let .failed(error):
                    failedSection(error)
                }
            }
            .formStyle(.grouped)
            .accessibilityLabel(Text(ShellText.refusal("refusal.window.label")))
            Divider()
            buttonBar
        }
        .frame(minWidth: 580, idealWidth: 660, minHeight: 540, idealHeight: 700)
        .task { model.start() }
        .onDisappear { model.stop() }
        .onAppear { pasteFocused = true }
        .task(id: undoManager.map(ObjectIdentifier.init)) { model.undoManager = undoManager }
    }

    // MARK: Input

    private var inputSection: some View {
        Section {
            ZStack(alignment: .topLeading) {
                TextEditor(text: $model.text)
                    .font(Font.ds.body)
                    .focused($pasteFocused)
                    .frame(minHeight: model.result == nil ? 96 : 52, idealHeight: model.result == nil ? 112 : 52)
                    .scrollContentBackground(.hidden)
                    .accessibilityLabel(Text(ShellText.refusal("refusal.paste.label", plain: "refusal.plain.paste.label")))
                    .accessibilityHint(Text(ShellText.refusal("refusal.paste.hint", plain: "refusal.plain.paste.hint")))
                if model.text.isEmpty {
                    Text(ShellText.refusal("refusal.paste.prompt"))
                        .font(Font.ds.body).foregroundStyle(Color.ds.labelTertiary)
                        .padding(.leading, DS.Space.xs).padding(.top, DS.Space.xs)
                        .allowsHitTesting(false).accessibilityHidden(true)
                }
            }
            Picker(selection: $model.agent) {
                Text(ShellText.refusal("refusal.agent.any", plain: "refusal.plain.agent.any")).tag(String?.none)
                if !model.agents.isEmpty { Divider() }
                ForEach(model.agents, id: \.self) { name in
                    Text(verbatim: AgentWords.agent(name)).tag(String?.some(name))
                }
            } label: { Text(ShellText.refusal("refusal.agent.label", plain: "refusal.plain.agent.label")) }
            Picker(selection: $model.path) {
                Text(ShellText.refusal("refusal.path.anywhere")).tag(String?.none)
                if !model.folders.isEmpty { Divider() }
                ForEach(model.folders, id: \.self) { folder in
                    Text(verbatim: AgentWords.folder(folder)).tag(String?.some(folder))
                }
            } label: { Text(ShellText.refusal("refusal.path.label")) }
        } header: {
            Text(ShellText.refusal("refusal.paste.label", plain: "refusal.plain.paste.label"))
        }
    }

    // MARK: States

    private var emptySection: some View {
        Section {
            ContentUnavailableView {
                Label { Text(ShellText.refusal("refusal.empty.title")) } icon: { Image(systemName: "questionmark.bubble") }
            } description: {
                Text(ShellText.refusal("refusal.empty.body", plain: "refusal.plain.empty.body"))
            } actions: {
                Button { model.tryExample() } label: { Text(ShellText.refusal("refusal.action.example")) }
            }
            .frame(maxWidth: .infinity)
        }
    }

    private var analysingSection: some View {
        Section {
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(ShellText.refusal("refusal.analysing", plain: "refusal.plain.analysing")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .combine)
        }
    }

    private func stateSection(symbol: String, title: String.LocalizationValue, body: String.LocalizationValue, retry: Bool) -> some View {
        Section {
            ContentUnavailableView {
                Label { Text(ShellText.refusal(title)) } icon: { Image(systemName: symbol) }
            } description: {
                Text(ShellText.refusal(body))
            } actions: {
                if retry { Button { model.analyse() } label: { Text(ShellText.refusal("refusal.action.retry")) } }
            }
            .frame(maxWidth: .infinity)
        }
    }

    private func failedSection(_ error: ShellError) -> some View {
        Section {
            ContentUnavailableView {
                Label { Text(ShellText.refusal("refusal.failed.title")) } icon: { Image(systemName: "exclamationmark.triangle") }
            } description: {
                Text(error.copy)
            } actions: {
                Button { model.analyse() } label: { Text(ShellText.refusal("refusal.action.retry")) }
            }
            .frame(maxWidth: .infinity)
        }
    }

    // MARK: Buttons

    private var buttonBar: some View {
        HStack(spacing: DS.Space.s) {
            if model.result != nil {
                Button { model.startOver() } label: { Text(ShellText.refusal("refusal.action.startOver")) }
            }
            Spacer(minLength: 0)
            Button(role: .cancel) { close() } label: { Text(ShellText.refusal("refusal.action.done")) }
                .keyboardShortcut(.cancelAction)
            Button { model.analyse() } label: { Text(ShellText.refusal("refusal.action.analyse")) }
                .keyboardShortcut(.return, modifiers: .command)
                .buttonStyle(.borderedProminent)
                .disabled(!model.canAnalyse)
                .help(Text(ShellText.refusal("refusal.action.analyse.help")))
        }
        .padding(DS.Space.m)
    }
}

// MARK: - The report

/// The report of one refusal: what it reads as, the sources, anything that says otherwise, and the fixes.
private struct ResultSections: View {
    let model: RefusalReportModel
    let result: RefusalsAnalyseResult

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Label { Text(RefusalWords.basis(result.basis)) } icon: { Image(systemName: basisSymbol) }
                    .font(Font.ds.bodyEmph)
                if let premise = result.premise {
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                        Text(ShellText.refusal("refusal.premise.label")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        Text(verbatim: "“\(premise)”").font(Font.ds.callout)
                    }
                    .accessibilityElement(children: .combine)
                }
                Text(ShellText.refusal("refusal.basis.method")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
            .accessibilityElement(children: .combine)
        } header: {
            Text(ShellText.refusal("refusal.result.label"))
        }

        if !result.sources.isEmpty {
            Section {
                ForEach(Array(result.sources.enumerated()), id: \.offset) { _, source in
                    RefusalSourceRow(model: model, source: source)
                }
            } header: {
                Text(ShellText.refusal("refusal.sources.header"))
            } footer: {
                checkedFooter
            }
        } else {
            noSource
        }

        if !result.contradictedBy.isEmpty {
            Section {
                ForEach(Array(result.contradictedBy.enumerated()), id: \.offset) { _, source in
                    RefusalSourceRow(model: model, source: source, showsStatus: false)
                }
            } header: {
                Text(ShellText.refusal("refusal.otherwise.header"))
            }
        }

        if !result.alreadyRefuted.isEmpty {
            Section {
                ForEach(result.alreadyRefuted, id: \.self) { statement in
                    Label { Text(verbatim: statement) } icon: { Image(systemName: "xmark.circle") }
                }
            } header: {
                Text(ShellText.refusal("refusal.refuted.header"))
            }
        }

        if !result.fixes.isEmpty {
            Section {
                RefusalFixes(model: model)
            } header: {
                Text(ShellText.refusal("refusal.fixes.header"))
            }
        }
    }

    private var basisSymbol: String {
        switch result.basis {
        case "directive": "list.bullet.rectangle"
        case "premise": "questionmark.diamond"
        case "policy": "hand.raised"
        case "harness": "terminal"
        case "session": "bubble.left.and.text.bubble.right"
        default: "questionmark.circle"
        }
    }

    /// "No source found" with what was checked, or, for a safety limit or a tool error, that it isn't the project's.
    @ViewBuilder private var noSource: some View {
        Section {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                if model.isOutsideProject {
                    Text(result.basis == "policy" ? ShellText.refusal("refusal.policy.body") : ShellText.refusal("refusal.harness.body", plain: "refusal.plain.harness.body"))
                        .font(Font.ds.body)
                } else {
                    Label { Text(ShellText.refusal("refusal.nosource.title")).font(Font.ds.bodyEmph) } icon: { Image(systemName: "magnifyingglass") }
                    Text(ShellText.refusal("refusal.nosource.body", plain: "refusal.plain.nosource.body")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
            }
            .accessibilityElement(children: .combine)
        } header: {
            Text(ShellText.refusal("refusal.sources.header"))
        } footer: {
            if !model.isOutsideProject { checkedFooter }
        }
    }

    /// What was looked at, so that "no source" is an honest answer.
    private var checkedFooter: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            if result.checked.instructionFiles == 0 {
                Text(ShellText.refusal("refusal.checked.none", plain: "refusal.plain.checked.none"))
            } else {
                Text(ShellText.refusal("refusal.checked.rules \(Int(result.checked.instructions))"))
            }
            if result.checked.premiseSearched { Text(ShellText.refusal("refusal.checked.premise")) }
            if result.checked.truncated { Text(ShellText.refusal("refusal.checked.truncated")) }
        }
        .font(Font.ds.caption)
        .foregroundStyle(Color.ds.labelTertiary)
        .accessibilityElement(children: .combine)
    }
}

/// One source: where it is (a link into the reader), what it says, how it matched, and whether it still holds.
private struct RefusalSourceRow: View {
    let model: RefusalReportModel
    let source: RefusalSource
    /// How it matched and whether it still holds: for a source of the refusal, not for what says otherwise.
    var showsStatus = true

    private var place: String { RefusalWords.place(source) }
    private var openable: Bool { model.openRequest(source) != nil }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            if !place.isEmpty {
                if openable {
                    Button { model.open(source) } label: {
                        Label { Text(verbatim: place).font(Font.ds.captionMono) } icon: { Image(systemName: "doc.text") }
                    }
                    .buttonStyle(.link)
                    .help(Text(ShellText.refusal("refusal.source.show")))
                    .accessibilityLabel(Text(ShellText.refusal("refusal.source.show.label \(place)")))
                } else {
                    Label { Text(verbatim: place).font(Font.ds.captionMono) } icon: { Image(systemName: "doc.text") }
                }
            }
            Text(verbatim: "“\(source.text)”").font(Font.ds.body).textSelection(.enabled)
            if showsStatus { HStack(spacing: DS.Space.m) {
                Text(RefusalWords.match(source.match)).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                Label { Text(RefusalWords.currency(source.currency)) } icon: { Image(systemName: currencySymbol) }
                    .font(Font.ds.caption)
                    .foregroundStyle(RefusalWords.isDoubtful(source.currency) ? Color.ds.signalWatch : Color.ds.labelSecondary)
                if let origin = RefusalWords.origin(source.origin) {
                    Text(origin).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
            } }
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .contain)
    }

    private var currencySymbol: String {
        switch source.currency {
        case "current": "checkmark.circle"
        case "superseded": "clock.arrow.circlepath"
        case "contradicted": "exclamationmark.triangle"
        case "hedged": "questionmark.circle"
        default: "circle.dashed"
        }
    }
}

/// The fixes as actions: copy the correction, open the source, record that the premise isn't true.
private struct RefusalFixes: View {
    @Bindable var model: RefusalReportModel

    var body: some View {
        if let correction = model.correction {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Text(verbatim: correction).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).textSelection(.enabled)
                HStack(spacing: DS.Space.s) {
                    Button { model.copyCorrection() } label: {
                        Label { Text(ShellText.refusal("refusal.fix.copy", plain: "refusal.plain.fix.copy")) } icon: { Image(systemName: "doc.on.doc") }
                    }
                    .keyboardShortcut("c", modifiers: [.shift, .command])
                    .help(Text(ShellText.refusal("refusal.fix.copy.help", plain: "refusal.plain.fix.copy.help")))
                    if model.copied {
                        Label { Text(ShellText.refusal("refusal.fix.copied")) } icon: { Image(systemName: "checkmark") }
                            .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    }
                }
            }
        }
        if let target = model.openTarget {
            Button { model.open(target.source) } label: {
                Label { Text(ShellText.refusal("refusal.fix.open \(RefusalWords.place(target.source))")) } icon: { Image(systemName: "arrow.up.forward.square") }
            }
            .help(Text(ShellText.refusal("refusal.fix.open.help")))
        }
        if let fact = model.refutation {
            recordRow(fact)
        }
    }

    @ViewBuilder private func recordRow(_ fact: RefutationPrefill) -> some View {
        switch model.recording {
        case .none, .failed:
            Button { model.askToRecord() } label: {
                Label { Text(ShellText.refusal("refusal.fix.record")) } icon: { Image(systemName: "xmark.seal") }
            }
            .help(Text(ShellText.refusal("refusal.fix.record.help", plain: "refusal.plain.fix.record.help")))
            if model.recording == .failed {
                Text(ShellText.refusal("refusal.record.failed")).font(Font.ds.caption).foregroundStyle(Color.ds.signalWatch)
            }
        case .asking, .saving:
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Text(ShellText.refusal("refusal.record.statement \("\(fact.subject) \(fact.predicate) \(fact.object)")")).font(Font.ds.bodyEmph)
                TextField(text: $model.reason, prompt: Text(ShellText.refusal("refusal.record.reason.prompt"))) {
                    Text(ShellText.refusal("refusal.record.reason.label"))
                }
                .onSubmit { model.record() }
                HStack(spacing: DS.Space.s) {
                    Button(role: .cancel) { model.cancelRecord() } label: { Text(ShellText.refusal("refusal.record.cancel")) }
                    Button { model.record() } label: { Text(ShellText.refusal("refusal.record.confirm")) }
                        .disabled(!model.canRecord)
                    if model.recording == .saving { ProgressView().controlSize(.small) }
                }
            }
        case .recorded:
            HStack(spacing: DS.Space.s) {
                Label { Text(ShellText.refusal("refusal.record.done", plain: "refusal.plain.record.done")) } icon: { Image(systemName: "checkmark.circle") }
                Spacer(minLength: 0)
                Button { model.undoRecording() } label: { Text(ShellText.refusal("refusal.record.undo")) }
            }
        case .undone:
            Label { Text(ShellText.refusal("refusal.record.undone")) } icon: { Image(systemName: "arrow.uturn.backward") }
                .foregroundStyle(Color.ds.labelSecondary)
        }
    }
}
