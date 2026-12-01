import PlumbClient
import SwiftUI

/// "Check Plumb's Guesses" (design/ideas.ai-curator.md section 2): Mail-style list and detail. The list groups the
/// AI's suggestions by system and kind; the detail is one card with what Plumb shows now, what the AI suggests,
/// the quotes it rests on, and Accept / Not This / Edit. Keyboard first: ↑↓ move through the list, Return accepts,
/// Delete turns a suggestion down, ⌘E edits, ⌘Z (Edit › Undo) reverses the last step.
struct CuratorView: View {
    @Bindable var model: CuratorModel
    @Environment(\.undoManager) private var undoManager

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(LocalizedStringResource(stringLiteral: CuratorText.loading))
            case .unavailable:
                StateView.empty(
                    symbol: "exclamationmark.circle", title: LocalizedStringResource(stringLiteral: CuratorText.unavailableTitle),
                    message: LocalizedStringResource(stringLiteral: CuratorText.unavailableBody)
                )
            case let .failed(error):
                StateView.failure(error, retry: { Task { await model.load() } })
            case .empty:
                StateView.empty(
                    symbol: "checkmark.circle", title: LocalizedStringResource(stringLiteral: CuratorText.emptyTitle),
                    message: LocalizedStringResource(stringLiteral: CuratorText.emptyBody)
                )
            case .ready:
                columns
            }
        }
        .task {
            await model.load()
            await model.refreshRewrites()
        }
        .onAppear { model.undoManager = undoManager }
        .onChange(of: undoManager) { _, new in model.undoManager = new }
        .navigationTitle(CuratorText.title)
        .accessibilityIdentifier("curator")
    }

    private var columns: some View {
        VStack(spacing: 0) {
            CuratorHeader(model: model)
            Divider()
            HStack(spacing: 0) {
                CuratorList(model: model).frame(minWidth: 260, idealWidth: 320, maxWidth: 400)
                Divider()
                Group {
                    if let s = model.selectedSuggestion {
                        CuratorCard(model: model, suggestion: s).id(s.id)
                    } else if model.allChecked && model.waiting == 0 {
                        StateView.empty(
                            symbol: "checkmark.circle", title: LocalizedStringResource(stringLiteral: CuratorText.doneTitle),
                            message: LocalizedStringResource(stringLiteral: CuratorText.doneBody)
                        )
                    } else if model.pending.isEmpty {
                        StateView.loading(LocalizedStringResource(stringLiteral: CuratorText.waiting(model.waiting)))
                    } else {
                        StateView.empty(symbol: "sidebar.left", title: LocalizedStringResource(stringLiteral: CuratorText.noSelection))
                    }
                }
                .frame(minWidth: 420, maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .background(Color.ds.bgContent)
    }
}

// MARK: Header

private struct CuratorHeader: View {
    let model: CuratorModel

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: CuratorText.title).font(.headline)
                Text(verbatim: CuratorText.intro).font(.subheadline).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .help(Text(verbatim: CuratorText.introHelp))
            }
            Spacer(minLength: 12)
            VStack(alignment: .trailing, spacing: 2) {
                Text(verbatim: counts).font(.subheadline.monospacedDigit())
                FixEverythingButton(model: model)
                if model.proposedRewrites > 0 {
                    Text(verbatim: CuratorText.fixProposed(model.proposedRewrites)).font(.caption).foregroundStyle(.secondary)
                }
                if model.waiting > 0 {
                    Label { Text(verbatim: CuratorText.waiting(model.waiting)) } icon: { ProgressView().controlSize(.mini) }
                        .font(.caption).foregroundStyle(.secondary)
                        .help(Text(verbatim: CuratorText.waitingHelp))
                }
            }
            .help(Text(verbatim: CuratorText.countsHelp))
            .accessibilityElement(children: .combine)
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
        .background(.bar)
    }

    private var counts: String {
        var parts = [CuratorText.toCheck(model.pending.count)]
        let c = model.count
        if c.accepted > 0 { parts.append(CuratorText.accepted(c.accepted)) }
        if c.notThis > 0 { parts.append(CuratorText.notThisCount(c.notThis)) }
        return parts.joined(separator: " · ")
    }
}

// MARK: List

private struct CuratorList: View {
    @Bindable var model: CuratorModel
    @State private var confirming: CuratorModel.Group?

    var body: some View {
        List(selection: Binding(get: { model.selected }, set: { model.select($0) })) {
            ForEach(model.groups) { group in
                Section {
                    ForEach(group.items) { s in
                        CuratorRow(suggestion: s).tag(s.id)
                    }
                } header: {
                    GroupHeader(group: group, disabled: model.working) { confirming = group }
                }
            }
        }
        .listStyle(.sidebar)
        .accessibilityLabel(Text(verbatim: CuratorText.title))
        .confirmationDialog(
            confirming.map { CuratorText.acceptAllQuestion($0.bulkPlan.accepting.count, system: $0.system.label) } ?? "",
            isPresented: Binding(get: { confirming != nil }, set: { if !$0 { confirming = nil } }),
            presenting: confirming
        ) { group in
            Button(CuratorText.acceptAllConfirm(group.bulkPlan.accepting.count)) {
                Task { await model.acceptAll(in: group.id) }
            }
            .keyboardShortcut(.defaultAction)
            Button(CuratorText.cancel, role: .cancel) {}
        } message: { group in
            Text(verbatim: CuratorText.acceptAllMessage(group.bulkPlan))
        }
    }
}

private struct GroupHeader: View {
    let group: CuratorModel.Group
    let disabled: Bool
    let acceptAll: () -> Void

    var body: some View {
        let plan = group.bulkPlan
        HStack(spacing: 6) {
            Text(verbatim: CuratorText.groupTitle(group)).lineLimit(2)
            Spacer(minLength: 4)
            Button(CuratorText.acceptAll, action: acceptAll)
                .buttonStyle(.borderless)
                .font(.caption)
                .disabled(disabled || plan.accepting.isEmpty)
                .help(Text(verbatim: plan.accepting.isEmpty ? CuratorText.acceptAllNoneHelp : CuratorText.acceptAllHelp))
        }
    }
}

private struct CuratorRow: View {
    let suggestion: CuratorSuggestion

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: suggestion.subject.label).font(.body.weight(.medium)).lineLimit(1)
            Text(verbatim: CuratorText.suggestion(suggestion)).font(.subheadline).foregroundStyle(.secondary).lineLimit(2)
            if !suggestion.hasAnswer {
                Label { Text(verbatim: CuratorText.rowNotSure) } icon: { Image(systemName: "questionmark.circle") }
                    .font(.caption).foregroundStyle(.secondary)
            } else if suggestion.removes {
                Label { Text(verbatim: CuratorText.rowRemoves) } icon: { Image(systemName: "exclamationmark.triangle") }
                    .font(.caption).foregroundStyle(.orange)
                    .help(Text(verbatim: CuratorText.removesHelp))
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

// MARK: Card

private struct CuratorCard: View {
    @Bindable var model: CuratorModel
    let suggestion: CuratorSuggestion
    @State private var editing = false

    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: suggestion.subject.label).font(.title2.weight(.semibold)).textSelection(.enabled)
                        Text(verbatim: CuratorText.groupTitle(.init(system: suggestion.system, kind: suggestion.kind, items: [])))
                            .font(.subheadline).foregroundStyle(.secondary)
                    }
                    Block(title: CuratorText.showsNow, help: CuratorText.showsNowHelp) {
                        Text(verbatim: suggestion.shows).textSelection(.enabled)
                    }
                    Block(title: CuratorText.aiSuggests, help: CuratorText.aiSuggestsHelp) {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(verbatim: CuratorText.suggestion(suggestion)).font(.body.weight(.medium)).textSelection(.enabled)
                            HStack(spacing: 8) {
                                Text(verbatim: CuratorText.sureness(suggestion.confidence))
                                    .help(Text(verbatim: CuratorText.surenessHelp(suggestion.confidence)))
                                Text(verbatim: "·").accessibilityHidden(true)
                                Text(verbatim: CuratorText.madeBy(suggestion)).help(Text(verbatim: CuratorText.madeByHelp))
                            }
                            .font(.caption).foregroundStyle(.secondary)
                        }
                    }
                    if suggestion.removes {
                        Label {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: CuratorText.removesTitle).font(.body.weight(.medium))
                                if let note = suggestion.note, !note.isEmpty { Text(verbatim: note) }
                            }
                        } icon: {
                            Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
                        }
                        .help(Text(verbatim: CuratorText.removesHelp))
                        .accessibilityElement(children: .combine)
                    }
                    if let why = suggestion.why, !why.isEmpty {
                        Block(title: CuratorText.why, help: nil) { Text(verbatim: why).textSelection(.enabled) }
                    }
                    Block(title: CuratorText.evidence, help: CuratorText.evidenceHelp) {
                        let quotes = suggestion.evidence.filter { !($0.quote ?? "").isEmpty }
                        if quotes.isEmpty {
                            Text(verbatim: CuratorText.noEvidence).foregroundStyle(.secondary)
                        } else {
                            VStack(alignment: .leading, spacing: 10) {
                                ForEach(Array(quotes.enumerated()), id: \.offset) { _, e in
                                    QuoteView(evidence: e)
                                }
                            }
                        }
                    }
                }
                .frame(maxWidth: 640, alignment: .leading)
                .padding(20)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            Divider()
            buttons
        }
        .sheet(isPresented: $editing) {
            CuratorEditSheet(suggestion: suggestion) { answer, nothing in
                Task { await model.acceptEdited(answer: answer, nothing: nothing) }
            }
        }
    }

    private var buttons: some View {
        HStack(spacing: 10) {
            if model.working {
                ProgressView().controlSize(.small)
                Text(verbatim: CuratorText.working).font(.caption).foregroundStyle(.secondary)
            } else if let error = model.actionError {
                Label { Text(CuratorText.failed(error)) } icon: { Image(systemName: "exclamationmark.circle") }
                    .font(.caption).foregroundStyle(.red).lineLimit(2)
            }
            Spacer(minLength: 8)
            Button(CuratorText.edit) { editing = true }
                .keyboardShortcut("e", modifiers: .command)
                .disabled(!model.canDecide)
                .help(Text(verbatim: CuratorText.editHelp))
            Button(CuratorText.notThis) { Task { await model.notThis() } }
                .keyboardShortcut(.delete, modifiers: [])
                .disabled(!model.canDecide)
                .help(Text(verbatim: CuratorText.notThisHelp))
            Button(CuratorText.accept) { Task { await model.accept() } }
                .keyboardShortcut(.defaultAction)
                .disabled(!model.canAccept)
                .help(Text(verbatim: !suggestion.hasAnswer ? CuratorText.acceptNoAnswerHelp
                    : suggestion.removes ? CuratorText.acceptRemovesHelp : CuratorText.acceptHelp))
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
    }
}

private struct Block<Content: View>: View {
    let title: String
    let help: String?
    @ViewBuilder let content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: title).font(.caption.weight(.semibold)).foregroundStyle(.secondary).textCase(.uppercase)
                .help(help.map { Text(verbatim: $0) } ?? Text(verbatim: title))
                .accessibilityAddTraits(.isHeader)
            content
        }
    }
}

private struct QuoteView: View {
    let evidence: CuratorEvidence

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            RoundedRectangle(cornerRadius: 1.5).fill(Color.secondary.opacity(0.4)).frame(width: 3).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text(verbatim: "\u{201C}\(evidence.quote ?? "")\u{201D}").textSelection(.enabled)
                Text(verbatim: CuratorText.place(evidence.ref)).font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

// MARK: Edit

private struct CuratorEditSheet: View {
    let suggestion: CuratorSuggestion
    let save: (String, Bool) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var answer: String
    @State private var nothing = false
    @FocusState private var focused: Bool

    init(suggestion: CuratorSuggestion, save: @escaping (String, Bool) -> Void) {
        self.suggestion = suggestion
        self.save = save
        _answer = State(initialValue: (suggestion.target ?? suggestion.guess)?.label ?? "")
        _nothing = State(initialValue: suggestion.verdict == .change && suggestion.target == nil)
    }

    private var canSave: Bool { nothing || !answer.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(verbatim: CuratorText.editTitle).font(.headline)
            Text(verbatim: CuratorText.editPrompt(suggestion)).foregroundStyle(.secondary)
            TextField(CuratorText.editField, text: $answer, axis: .vertical)
                .lineLimit(1...8)
                .textFieldStyle(.roundedBorder)
                .disabled(nothing)
                .focused($focused)
            Toggle(CuratorText.editNothing, isOn: $nothing)
                .help(Text(verbatim: CuratorText.editNothingHelp))
            HStack {
                Spacer()
                Button(CuratorText.cancel, role: .cancel) { dismiss() }
                    .keyboardShortcut(.cancelAction)
                Button(CuratorText.editSave) { save(answer, nothing); dismiss() }
                    .keyboardShortcut(.defaultAction)
                    .disabled(!canSave)
                    .help(Text(verbatim: CuratorText.editSaveHelp))
            }
        }
        .padding(20)
        .frame(width: 460)
        .onAppear { focused = true }
    }
}


// MARK: Fix Everything

/// The header's Fix Everything (⌥⌘F): a sheet first, with the counts, then one bulk step.
private struct FixEverythingButton: View {
    let model: CuratorModel
    @State private var confirming = false

    var body: some View {
        let plan = model.fixEverythingPlan
        Button(CuratorText.fixButton) { confirming = true }
            .keyboardShortcut("f", modifiers: [.command, .option])
            .disabled(!model.canFixEverything)
            .help(Text(verbatim: plan.isEmpty ? CuratorText.fixNoneHelp : CuratorText.fixHelp))
            .confirmationDialog(
                CuratorText.fixQuestion(plan.accepting.count), isPresented: $confirming
            ) {
                Button(CuratorText.fixConfirm) { Task { await model.fixEverything() } }
                    .keyboardShortcut(.defaultAction)
                Button(CuratorText.cancel, role: .cancel) {}
            } message: {
                Text(verbatim: CuratorText.fixMessage(plan))
            }
    }
}
