import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// The palette panel (APP_DESIGN 4.5.18): the field, the grouped rows, one calm notice line and the footer. It draws
/// the model and sends keys to it; where it sits and what Return does belong to `PaletteLayer`.
struct PalettePanel: View {
    static let width: CGFloat = 640
    static let maxResultsHeight: CGFloat = 340

    @Bindable var model: PaletteModel
    var close: () -> Void = {}
    @FocusState private var fieldFocused: Bool
    @State private var contentHeight: CGFloat = 0
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        VStack(spacing: 0) {
            field
            if let line = model.readBack {
                PaletteReadBackLine(text: line, spoken: model.readBackSpoken ?? line, isPartial: model.readBackIsPartial)
            }
            Divider()
            if let subject = model.explainSubject, let repoID = model.context.repoID {
                // "How does ___ work?": answered on this Mac above the results (m89-15); nothing with AI off.
                PaletteExplainAnswer(subject: subject, repoID: repoID, close: close)
            }
            results
            if let notice = model.notice {
                PaletteNotice(notice: notice)
            }
            Divider()
            PaletteFooter(context: model.context, hasTokens: model.hasTokens)
        }
        .frame(width: Self.width)
        .dsGlass(in: RoundedRectangle(cornerRadius: DS.Radius.xl, style: .continuous))
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.palette("palette.panel.label")))
        .accessibilityAddTraits(.isModal)
        .onAppear {
            // Take the keyboard from whatever had it (the reader text, a list): SwiftUI focus alone does not pull first
            // responder away from an AppKit view, so typing went to the page behind the palette.
            NSApp.keyWindow?.makeFirstResponder(nil)
            fieldFocused = true
            DispatchQueue.main.async { fieldFocused = true }
        }
        .onChange(of: model.settledCount) { _, count in
            guard let count, model.hasQuery else { return }
            let results = count == 0
                ? String(localized: ShellText.palette("palette.a11y.none"))
                : String(localized: ShellText.palette("palette.a11y.results \(count)"))
            // What was understood comes first, so a person who cannot see the line under the field hears it too.
            AccessibilityNotification.Announcement([model.readBackSpoken, results].compactMap { $0 }.joined(separator: ". ")).post()
        }
    }

    // MARK: Field

    private var field: some View {
        HStack(spacing: 10) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 18, weight: .regular))
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            ForEach(model.tokens) { token in
                PaletteTokenCapsule(token: token) { model.removeToken(token.id) }
            }
            TextField(text: $model.query, prompt: Text(ShellText.palette(model.hasTokens ? "palette.field.prompt.tokens" : "palette.field.prompt"))) {
                Text(ShellText.palette("palette.field.label"))
            }
            .textFieldStyle(.plain)
            .font(.system(size: 20))
            .focused($fieldFocused)
            .autocorrectionDisabled()
            .onKeyPress(keys: [.upArrow, .downArrow, .tab, .return, .escape, .delete], phases: [.down, .repeat]) { press in
                handle(press)
            }
            if model.isSearching {
                ProgressView().controlSize(.small).accessibilityHidden(true)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }

    private func handle(_ press: KeyPress) -> KeyPress.Result {
        switch press.key {
        case .upArrow: model.moveSelection(by: -1)
        case .downArrow: model.moveSelection(by: 1)
        case .tab: model.jumpSection(forward: !press.modifiers.contains(.shift))
        case .escape:
            // Esc takes the filters off first (they become plain words again); the next Esc closes.
            if !model.removeAllTokens() { close() }
        case .delete:
            // Delete in an empty field turns the last filter back into text, as Mail's search tokens do.
            return model.removeLastToken() ? .handled : .ignored
        case .return:
            var modifiers: LinkClickModifiers = []
            if press.modifiers.contains(.command) { modifiers.insert(.command) }
            if press.modifiers.contains(.option) { modifiers.insert(.option) }
            if press.modifiers.contains(.shift) { modifiers.insert(.shift) }
            model.activateSelection(modifiers: modifiers)
        default: return .ignored
        }
        return .handled
    }

    // MARK: Results

    @ViewBuilder private var results: some View {
        if model.showsNoResults {
            PaletteNoResults(model: model)
        } else if model.sections.isEmpty && !model.hasQuery {
            PaletteEmpty(model: model)
        } else if model.sections.isEmpty, let gap = model.answerGap {
            PaletteAnswerGap(subject: gap).padding(.horizontal, 8).padding(.vertical, 6)
        } else if !model.sections.isEmpty {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0, pinnedViews: []) {
                        if let gap = model.answerGap { PaletteAnswerGap(subject: gap) }
                        ForEach(model.sections) { section in
                            PaletteSectionHeader(section: section)
                            ForEach(section.items) { item in
                                PaletteRow(item: item, isSelected: item.id == model.selection, terms: model.highlightTerms)
                                    .id(item.id)
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        model.selection = item.id
                                        model.activate(item, modifiers: .current())
                                    }
                                    // The row is a button to VoiceOver (`PaletteRow`): give it the click's action.
                                    .accessibilityAction(.default) {
                                        model.selection = item.id
                                        model.activate(item, modifiers: [])
                                    }
                            }
                        }
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 6)
                    .onGeometryChange(for: CGFloat.self, of: { $0.size.height }) { contentHeight = $0 }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: min(max(contentHeight, 1), Self.maxResultsHeight))
                .accessibilityElement(children: .contain)
                .accessibilityLabel(Text(ShellText.palette("palette.results.label")))
                .onChange(of: model.selection) { _, id in
                    if let id { proxy.scrollTo(id) }
                }
            }
        } else {
            // Typing, with nothing to show yet: keep the height steady so the panel does not jump.
            Color.clear.frame(height: 1)
        }
    }
}

// MARK: Parts

private struct PaletteSectionHeader: View {
    let section: PaletteSection

    var body: some View {
        Text(section.isAnswer ? ShellText.palette("palette.section.answer") : section.kind.map { $0.sectionTitle } ?? ShellText.palette("palette.section.recent"))
            .font(.ds.sectionLabel)
            .foregroundStyle(Color.ds.labelSecondary)
            .padding(.horizontal, 10)
            .padding(.top, 8)
            .padding(.bottom, 2)
            .accessibilityAddTraits(.isHeader)
    }
}

/// One row: the kind's symbol, the title with the matching words in bold, and under it the matching text of a section.
/// The words at the right are a path, a status or the menu a command is in; a command also shows its shortcut.
struct PaletteRow: View {
    let item: PaletteItem
    let isSelected: Bool
    let terms: [String]

    private var primary: Color { isSelected ? .white : Color.ds.labelPrimary }
    private var secondary: Color { isSelected ? .white.opacity(0.8) : Color.ds.labelSecondary }

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: item.kind.symbolName)
                .font(.system(size: 14))
                .frame(width: 20)
                .foregroundStyle(secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text(item.titleRanges.map { PaletteMatcher.highlighted(item.title, ranges: $0) } ?? PaletteMatcher.highlighted(item.title, terms: terms))
                    .font(.ds.body)
                    .fontWeight(item.answer == nil ? .regular : .semibold)
                    .foregroundStyle(primary)
                    .lineLimit(1)
                if let answer = item.answer {
                    if let statement = answer.statement {
                        Text(verbatim: statement).font(.ds.callout).foregroundStyle(secondary).lineLimit(2)
                    }
                    if let reason = answer.reason {
                        Text(verbatim: reason).font(.ds.callout).foregroundStyle(primary).lineLimit(3)
                    }
                    Text(verbatim: [answer.status, answer.source].compactMap { $0 }.joined(separator: " · "))
                        .font(.ds.caption).foregroundStyle(secondary).lineLimit(1).truncationMode(.middle)
                }
                if let snippet = item.snippet, !snippet.isEmpty {
                    Text(item.snippetRanges.map { PaletteMatcher.highlighted(snippet, ranges: $0) } ?? PaletteMatcher.highlighted(snippet, terms: terms))
                        .font(.ds.caption)
                        .foregroundStyle(secondary)
                        .lineLimit(1)
                }
            }
            Spacer(minLength: 8)
            if item.answer == nil, let detail = item.detail, !detail.isEmpty {
                Text(verbatim: detail)
                    .font(.ds.caption)
                    .foregroundStyle(secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .frame(maxWidth: 230, alignment: .trailing)
            }
            if let shortcut = item.shortcut {
                Text(verbatim: shortcut)
                    .font(.ds.caption)
                    .foregroundStyle(secondary)
                    .monospacedDigit()
                    .accessibilityHidden(true)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background {
            if isSelected {
                RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous).fill(Color(nsColor: .selectedContentBackgroundColor))
            }
        }
        .help(helpText)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: item.title))
        .accessibilityValue(Text(verbatim: accessibilityValue))
        .accessibilityHint(hint)
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }

    /// "Document, docs/engine/TRIM_CONTROL.md" or "Command, Go, ⌘[".
    private var accessibilityValue: String {
        var parts = [String(localized: item.kind == .document && item.snippet != nil ? ShellText.palette("palette.kind.section") : item.kind.singularTitle)]
        if let answer = item.answer {
            parts.insert(String(localized: ShellText.palette("palette.section.answer")), at: 0)
            parts.append(answer.spoken)
        } else if let detail = item.detail, !detail.isEmpty { parts.append(detail) }
        if let snippet = item.snippet, !snippet.isEmpty { parts.append(snippet) }
        if let shortcut = item.shortcut { parts.append(shortcut) }
        return parts.joined(separator: ", ")
    }

    private var hint: Text {
        item.matched.isEmpty ? Text(verbatim: "") : Text(ShellText.palette("palette.a11y.why \(item.matched.joined(separator: ", "))"))
    }

    /// Why the row is here: the words that matched.
    private var helpText: String {
        item.matched.isEmpty ? "" : String(localized: ShellText.palette("palette.a11y.why \(item.matched.joined(separator: ", "))"))
    }
}

private struct PaletteEmpty: View {
    let model: PaletteModel
    @Environment(\.aiReadings) private var aiReadings

    var body: some View {
        VStack(spacing: 4) {
            Text(ShellText.palette("palette.empty.title")).font(.ds.title3).foregroundStyle(Color.ds.labelPrimary)
            Text(ShellText.palette(PageNames.currentRegister == .plain ? "palette.plain.empty.detail" : "palette.empty.detail")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .multilineTextAlignment(.center)
            let examples = model.examples + (aiReadings?.enabled == true ? [model.explainExample].compactMap { $0 } : [])
            if !examples.isEmpty {
                HStack(spacing: 6) {
                    Text(ShellText.palette("palette.example.lead")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    ForEach(examples, id: \.self) { example in
                        Button { model.query = example } label: { Text(verbatim: "\u{201C}\(example)\u{201D}") }
                            .buttonStyle(.link)
                            .help(String(localized: ShellText.palette("palette.example.help \(example)")))
                    }
                }
                .padding(.top, 6)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 28)
        .padding(.horizontal, 24)
        .accessibilityElement(children: .combine)
    }
}

private struct PaletteNoResults: View {
    let model: PaletteModel

    var body: some View {
        VStack(spacing: 6) {
            Image(systemName: "magnifyingglass").font(.system(size: 22)).foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
            Text(ShellText.palette("palette.none.title \(model.displayQuery)"))
                .font(.ds.title3).foregroundStyle(Color.ds.labelPrimary).lineLimit(2).multilineTextAlignment(.center)
            Text(model.prefix != .none ? ShellText.palette("palette.none.detail.group") : model.hasTokens ? ShellText.palette("palette.none.detail.tokens") : ShellText.palette("palette.none.detail"))
                .font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            if model.prefix != .none {
                Button { model.clearPrefix() } label: { Text(ShellText.palette("palette.none.broaden")) }
                    .controlSize(.small)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 22)
        .padding(.horizontal, 24)
        .accessibilityElement(children: .contain)
    }
}

private struct PaletteNotice: View {
    let notice: PaletteModel.Notice

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: symbol).foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text(text).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 6)
        .accessibilityElement(children: .combine)
    }

    private var symbol: String {
        switch notice {
        case .offline: "bolt.horizontal.circle"
        case .indexing: "arrow.triangle.2.circlepath"
        case .searchUnavailable: "exclamationmark.circle"
        }
    }

    private var text: LocalizedStringResource {
        switch notice {
        case .offline: ShellText.palette("palette.notice.offline")
        case .indexing: ShellText.palette("palette.notice.indexing")
        case .searchUnavailable: ShellText.palette(PageNames.currentRegister == .plain ? "palette.plain.notice.unavailable" : "palette.notice.unavailable")
        }
    }
}

/// The footer: where the search looks (repository and scope) and the keys.
private struct PaletteFooter: View {
    let context: PaletteContext
    var hasTokens = false

    var body: some View {
        HStack(spacing: 12) {
            Text(scopeText)
                .lineLimit(1)
                .truncationMode(.tail)
                .help(context.textSearchMatchesScope ? "" : String(localized: ShellText.palette("palette.footer.checkout.help")))
            Spacer(minLength: 8)
            Text(ShellText.palette(hasTokens ? "palette.hints.tokens" : "palette.hints")).lineLimit(1).fixedSize()
        }
        .font(.ds.caption)
        .foregroundStyle(Color.ds.labelSecondary)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
    }

    private var scopeText: LocalizedStringResource {
        context.textSearchMatchesScope
            ? ShellText.palette("palette.footer.scope \(context.title)")
            : ShellText.palette("palette.footer.scope.checkout \(context.title)")
    }
}

// MARK: Understanding

/// A word the palette read as a filter, drawn as Mail draws a search token: a capsule with the words and a remove
/// button. Delete in an empty field and Esc take them off.
private struct PaletteTokenCapsule: View {
    let token: PaletteToken
    let remove: () -> Void

    var body: some View {
        HStack(spacing: 3) {
            Text(verbatim: token.title)
                .font(.system(size: 14, weight: .medium))
                .lineLimit(1)
            Button(action: remove) {
                Image(systemName: "xmark").font(.system(size: 9, weight: .bold))
            }
            .buttonStyle(.plain)
            .accessibilityHidden(true)
        }
        .foregroundStyle(Color.ds.labelPrimary)
        .padding(.leading, 9)
        .padding(.trailing, 7)
        .padding(.vertical, 3)
        .background(Capsule(style: .continuous).fill(Color(nsColor: .quaternaryLabelColor).opacity(0.5)))
        .help(token.help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: token.spoken))
        .accessibilityHint(Text(ShellText.palette("palette.token.a11y.hint")))
        .accessibilityAction(named: Text(ShellText.palette("palette.token.a11y.remove")), remove)
    }
}

/// The one line under the field that says how the question was read.
private struct PaletteReadBackLine: View {
    let text: String
    let spoken: String
    let isPartial: Bool

    var body: some View {
        Text(verbatim: text)
            .font(.ds.callout)
            .foregroundStyle(Color.ds.labelSecondary)
            .lineLimit(1)
            .truncationMode(.tail)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 16)
            .padding(.bottom, 8)
            .help(isPartial ? String(localized: ShellText.palette("palette.readback.partial.help")) : String(localized: ShellText.palette("palette.readback.help")))
            .accessibilityLabel(Text(verbatim: spoken))
    }
}

/// A "why" question the repository has no recorded reason for: said plainly, not hidden.
private struct PaletteAnswerGap: View {
    let subject: String

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(ShellText.palette("palette.gap.title \(subject)")).font(.ds.body).fontWeight(.semibold).foregroundStyle(Color.ds.labelPrimary)
            Text(ShellText.palette("palette.gap.detail")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .accessibilityElement(children: .combine)
    }
}

/// The palette's answer to "How does ___ work?" (the Questions gallery's first question, APP_DESIGN 11.9 `explainArea`):
/// asked half a second after the question stops changing, written on this Mac, with numbered sources that open in the
/// reader. Labelled a hypothesis with Why?; with AI off or unavailable the palette is exactly as it was.
private struct PaletteExplainAnswer: View {
    let subject: String
    let repoID: String
    var close: () -> Void
    @Environment(\.aiReadings) private var aiReadings
    @Environment(\.openURL) private var openURL
    @State private var asked: String?

    var body: some View {
        VStack(spacing: 0) {
            Color.clear.frame(height: 0).accessibilityHidden(true)
            if let asked, let reading = aiReadings?.model(
                repoID: repoID, task: .answerCite, subject: AISubject(kind: "area", id: asked),
                question: AIJudgingText.text("aij.q.how.question \(asked)")
            ) {
                AIOffHidden(model: reading) {
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        Text(AIJudgingText.string("aij.q.how.answerAbout \(asked)")).font(.ds.caption)
                            .foregroundStyle(Color.ds.labelTertiary)
                        ExplainAnswer(model: reading) { ref in
                            close()
                            AIEvidenceOpening.open(ref, repoID: repoID, documentOpening: nil, openURL: openURL)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 18)
                    .padding(.vertical, 10)
                    .task(id: asked) { reading.start() }
                    .onDisappear { reading.stop() }
                }
            }
        }
        .task(id: subject) {
            // Wait for the question to settle: a model run per keystroke would be waste.
            try? await Task.sleep(for: .milliseconds(500))
            if !Task.isCancelled { asked = subject }
        }
    }
}
