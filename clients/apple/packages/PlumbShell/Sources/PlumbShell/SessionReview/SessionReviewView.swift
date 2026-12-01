import PlumbClient
import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

/// Session review (APP_DESIGN 4.5.22): timeline of turns, the transcript, and an inspector with what the agent had
/// read at this turn and why it decided what it decided. Reading areas are solid paper; only the header bar is glass.
struct SessionReviewView: View {
    @Bindable var model: SessionReviewModel

    var body: some View {
        Group {
            switch model.phase {
            case .importing:
                StateView.loading(LocalizedStringResource(stringLiteral: SessionReviewText.importingTitle))
            case .loading:
                StateView.loading(LocalizedStringResource(stringLiteral: SessionReviewText.loadingTitle))
            case .unavailable:
                StateView.empty(
                    symbol: "exclamationmark.circle", title: LocalizedStringResource(stringLiteral: SessionReviewText.unavailableTitle),
                    message: LocalizedStringResource(stringLiteral: SessionReviewText.unavailableBody)
                )
            case let .failed(error):
                StateView.failure(SessionReviewText.failure(error), retry: { Task { await model.load() } })
            case .empty:
                StateView.empty(
                    symbol: "text.bubble", title: LocalizedStringResource(stringLiteral: SessionReviewText.emptyTitle),
                    message: LocalizedStringResource(stringLiteral: SessionReviewText.emptyBody)
                )
            case .ready:
                columns
            }
        }
        .task { await model.load() }
        .navigationTitle(SessionReviewText.windowTitle)
        .accessibilityIdentifier("sessionreview")
    }

    private var columns: some View {
        VStack(spacing: 0) {
            ReviewHeaderBar(model: model)
            Divider()
            HStack(spacing: 0) {
                TimelineColumn(model: model).frame(minWidth: 190, idealWidth: 230, maxWidth: 280)
                Divider()
                TranscriptColumn(model: model).frame(minWidth: 320, maxWidth: .infinity)
                Divider()
                InspectorColumn(model: model).frame(minWidth: 300, idealWidth: 340, maxWidth: 420)
            }
        }
        .background(Color.ds.bgContent)
    }
}

private struct ReviewHeaderBar: View {
    let model: SessionReviewModel

    var body: some View {
        HStack(spacing: 12) {
            if let h = model.header {
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: SessionReviewText.subtitle(h)).font(.headline)
                    HStack(spacing: 8) {
                        Text(h.startedAt, format: .dateTime.day().month().hour().minute())
                        if !h.readsKnown {
                            Label { Text(verbatim: SessionReviewText.readsUnknown) } icon: { Image(systemName: "questionmark.circle") }
                        }
                        if h.redactions > 0 {
                            Label { Text(verbatim: SessionReviewText.hidden(Int(h.redactions))) } icon: { Image(systemName: "eye.slash") }
                                .help(Text(verbatim: SessionReviewText.hiddenHelp))
                        }
                    }
                    .font(.subheadline).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 8)
            Button { model.goPrevious() } label: { Label { Text(verbatim: SessionReviewText.previousTitle) } icon: { Image(systemName: "chevron.up") } }
                .keyboardShortcut(.upArrow, modifiers: .command)
                .disabled(!model.canGoPrevious)
                .help(Text(verbatim: SessionReviewText.previousHelp))
            Button { model.goNext() } label: { Label { Text(verbatim: SessionReviewText.nextTitle) } icon: { Image(systemName: "chevron.down") } }
                .keyboardShortcut(.downArrow, modifiers: .command)
                .disabled(!model.canGoNext)
                .help(Text(verbatim: SessionReviewText.nextHelp))
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
        .background(.bar)
    }
}

// MARK: Timeline

private struct TimelineColumn: View {
    @Bindable var model: SessionReviewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ColumnTitle(SessionReviewText.timelineTitle, help: SessionReviewText.timelineHelp)
            List(model.turns, id: \.n, selection: Binding(get: { model.selected }, set: { if let n = $0 { model.select(n) } })) { turn in
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(verbatim: SessionReviewText.turnNumber(turn.n)).font(.caption).foregroundStyle(.secondary)
                        Text(verbatim: SessionReviewText.roleName(turn.role)).font(.body.weight(.medium))
                    }
                    ForEach(Array(turn.tools.enumerated()), id: \.offset) { _, call in
                        VStack(alignment: .leading, spacing: 0) {
                            Text(verbatim: SessionReviewText.tool(call)).font(.subheadline).lineLimit(2)
                            if call.outOfDate {
                                Text(verbatim: SessionReviewText.outOfDate).font(.caption).foregroundStyle(.orange)
                                    .help(Text(verbatim: SessionReviewText.outOfDateHelp))
                            }
                        }
                    }
                }
                .tag(turn.n)
                .accessibilityElement(children: .combine)
            }
            .listStyle(.sidebar)
        }
    }
}

// MARK: Transcript

private struct TranscriptColumn: View {
    @Bindable var model: SessionReviewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ColumnTitle(SessionReviewText.transcriptTitle, help: nil)
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 12) {
                        ForEach(model.turns, id: \.n) { turn in
                            TurnBlock(model: model, turn: turn).id(turn.n)
                        }
                    }
                    .padding(16)
                }
                .onChange(of: model.selected) { _, n in if let n { withAnimation(.default) { proxy.scrollTo(n, anchor: .center) } } }
                .onAppear { if let n = model.selected { proxy.scrollTo(n, anchor: .center) } }
            }
        }
        .background(Color.ds.bgContent)
    }
}

private struct TurnBlock: View {
    let model: SessionReviewModel
    let turn: TranscriptTurn
    private var isSelected: Bool { model.selected == turn.n }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: "\(SessionReviewText.turnNumber(turn.n)) · \(SessionReviewText.roleName(turn.role))")
                .font(.caption).foregroundStyle(.secondary)
            if !turn.text.isEmpty {
                Text(verbatim: turn.text).textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
            }
            if turn.truncated == true {
                Text(verbatim: SessionReviewText.shortened).font(.caption).foregroundStyle(.secondary)
            }
            if isSelected, turn.role == "assistant" {
                Button { Task { await model.explain() } } label: { Text(verbatim: SessionReviewText.whyTitle) }
                    .keyboardShortcut("d", modifiers: .command)
                    .help(Text(verbatim: SessionReviewText.whyHelp))
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(isSelected ? Color.accentColor.opacity(0.10) : Color.clear, in: RoundedRectangle(cornerRadius: 8))
        .contentShape(Rectangle())
        .onTapGesture { model.select(turn.n) }
        .accessibilityElement(children: .contain)
    }
}

// MARK: Inspector

private struct InspectorColumn: View {
    @Bindable var model: SessionReviewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ColumnTitle(SessionReviewText.inspectorTitle, help: nil)
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    contextSection
                    traceSection
                }
                .padding(16)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .background(Color.ds.bgContent)
    }

    private var contextSection: some View {
        VStack(alignment: .leading, spacing: 6) {
            SectionTitle(SessionReviewText.contextTitle(model.selected ?? 0), help: SessionReviewText.contextHelp)
            if let c = model.contextHere {
                Text(verbatim: SessionReviewText.contextSummary(docs: Int(c.docsRead), tokens: Int(c.approxTokens)))
            } else {
                Text(verbatim: SessionReviewText.contextNone).foregroundStyle(.secondary)
            }
            ForEach(Array(model.readsSoFar.enumerated()), id: \.offset) { _, read in
                VStack(alignment: .leading, spacing: 0) {
                    Text(verbatim: SessionReviewText.opened(read.call)).font(.subheadline)
                    HStack(spacing: 6) {
                        Text(verbatim: SessionReviewText.turnNumber(read.turn))
                        if let rev = SessionReviewText.revision(read.call) { Text(verbatim: rev) }
                    }
                    .font(.caption).foregroundStyle(.secondary)
                    if read.call.outOfDate {
                        Text(verbatim: SessionReviewText.changedSince(read.call.currentRev)).font(.caption).foregroundStyle(.orange)
                            .help(Text(verbatim: SessionReviewText.outOfDateHelp))
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    @ViewBuilder private var traceSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(SessionReviewText.traceTitle, help: SessionReviewText.traceHelp)
            switch model.trace {
            case .idle:
                Text(verbatim: model.canExplain ? SessionReviewText.traceIdle : SessionReviewText.traceIdleNotAgent)
                    .foregroundStyle(.secondary)
            case .tracing:
                Text(verbatim: SessionReviewText.tracing).foregroundStyle(.secondary)
            case let .failed(error):
                Text(SessionReviewText.failure(error))
                Button { Task { await model.explain() } } label: { Text(verbatim: SessionReviewText.tryAgain) }
            case let .ready(result, _):
                TraceResultView(model: model, result: result)
            }
        }
    }
}

private struct TraceResultView: View {
    let model: SessionReviewModel
    let result: SessionsWhyResult

    var body: some View {
        ForEach(Array(result.premises.enumerated()), id: \.offset) { _, p in
            VStack(alignment: .leading, spacing: 3) {
                Text(verbatim: p.text).font(.body.weight(.medium))
                Text(verbatim: SessionReviewText.strength(p.strength)).font(.caption).foregroundStyle(p.strength == .stated ? Color.secondary : Color.orange)
                    .help(Text(verbatim: SessionReviewText.strengthHelp(p.strength)))
                Text(verbatim: p.basis).font(.subheadline).foregroundStyle(.secondary)
                Text(verbatim: SessionReviewText.cameIn(p.enteredTurn)).font(.caption).foregroundStyle(.secondary)
                if let s = p.source {
                    Text(verbatim: "\(s.path):\(s.lineStart)–\(s.lineEnd)").font(.caption)
                    Text(verbatim: "“\(s.quote)”").font(.subheadline).italic().textSelection(.enabled)
                    if s.outOfDate {
                        Text(verbatim: SessionReviewText.changedSince(s.currentRev)).font(.caption).foregroundStyle(.orange)
                            .help(Text(verbatim: SessionReviewText.outOfDateHelp))
                    }
                }
            }
            .accessibilityElement(children: .combine)
        }
        if !result.neverRead.isEmpty {
            SectionTitle(SessionReviewText.neverReadTitle, help: SessionReviewText.neverReadHelp)
            ForEach(Array(result.neverRead.enumerated()), id: \.offset) { _, d in
                VStack(alignment: .leading, spacing: 0) {
                    Text(verbatim: d.title).font(.subheadline.weight(.medium))
                    Text(verbatim: d.path).font(.caption).foregroundStyle(.secondary)
                    Text(verbatim: d.why).font(.subheadline)
                }
                .accessibilityElement(children: .combine)
            }
        }
        SectionTitle(SessionReviewText.faultTitle, help: SessionReviewText.faultHelp(result.fault))
        Text(verbatim: SessionReviewText.fault(result.fault))
        SectionTitle(SessionReviewText.fixesTitle, help: SessionReviewText.fixesHelp)
        if result.fixes.isEmpty {
            Text(verbatim: SessionReviewText.noFixes).foregroundStyle(.secondary)
        }
        ForEach(Array(result.fixes.enumerated()), id: \.offset) { i, fix in
            FixRow(model: model, fix: fix, index: i)
        }
    }
}

private struct FixRow: View {
    let model: SessionReviewModel
    let fix: CorrectionFix
    let index: Int

    var body: some View {
        let state = model.fixState(index)
        let blocker = SessionReviewModel.blocker(fix)
        VStack(alignment: .leading, spacing: 4) {
            Text(verbatim: fix.text).font(.subheadline).textSelection(.enabled)
            if let why = fix.why { Text(verbatim: why).font(.caption).foregroundStyle(.secondary) }
            HStack(spacing: 8) {
                Button { run() } label: { Text(verbatim: SessionReviewText.fixButton(fix)) }
                    .disabled(blocker != nil || state == .working || (state == .done && SessionReviewModel.writes(fix)))
                    .help(Text(verbatim: blocker ?? SessionReviewText.fixHelp(fix)))
                switch state {
                case .working: Text(verbatim: SessionReviewText.working).font(.caption).foregroundStyle(.secondary)
                case .done: Label { Text(verbatim: SessionReviewText.fixDone(fix)) } icon: { Image(systemName: "checkmark.circle") }.font(.caption).foregroundStyle(.secondary)
                case let .failed(error): Text(SessionReviewText.failure(error)).font(.caption).foregroundStyle(.red)
                case .idle: if let blocker { Text(verbatim: blocker).font(.caption).foregroundStyle(.secondary) }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func run() {
        if SessionReviewModel.writes(fix) {
            Task { await model.apply(fix, at: index) }
        } else {
            #if canImport(AppKit)
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(fix.text, forType: .string)
            #endif
            model.markCopied(index)
        }
    }
}

// MARK: Small pieces

private struct ColumnTitle: View {
    let text: String
    let help: String?
    init(_ text: String, help: String?) { self.text = text; self.help = help }

    var body: some View {
        Text(verbatim: text).font(.caption.weight(.semibold)).foregroundStyle(.secondary)
            .padding(.horizontal, 16).padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .help(Text(verbatim: help ?? ""))
            .accessibilityAddTraits(.isHeader)
    }
}

private struct SectionTitle: View {
    let text: String
    let help: String
    init(_ text: String, help: String) { self.text = text; self.help = help }

    var body: some View {
        Text(verbatim: text).font(.headline).help(Text(verbatim: help)).accessibilityHint(Text(verbatim: help))
            .accessibilityAddTraits(.isHeader)
    }
}
