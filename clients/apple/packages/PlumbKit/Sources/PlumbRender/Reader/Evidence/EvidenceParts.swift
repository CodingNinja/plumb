import PlumbDesign
import SwiftUI

/// Left to right, wrapping when the width runs out (chips, actions).
struct EvidenceFlow: Layout {
    var spacing: CGFloat = DS.Space.xs

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        arrange(width: proposal.width ?? .infinity, subviews: subviews).size
    }

    func placeSubviews(in bounds: CGRect, proposal _: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        let result = arrange(width: bounds.width, subviews: subviews)
        for (subview, origin) in zip(subviews, result.origins) {
            subview.place(at: CGPoint(x: bounds.minX + origin.x, y: bounds.minY + origin.y), proposal: .unspecified)
        }
    }

    private func arrange(width: CGFloat, subviews: Subviews) -> (size: CGSize, origins: [CGPoint]) {
        var origins: [CGPoint] = []
        var x: CGFloat = 0
        var y: CGFloat = 0
        var rowHeight: CGFloat = 0
        var maxX: CGFloat = 0
        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if x > 0, x + size.width > width {
                x = 0
                y += rowHeight + spacing
                rowHeight = 0
            }
            origins.append(CGPoint(x: x, y: y))
            x += size.width + spacing
            rowHeight = max(rowHeight, size.height)
            maxX = max(maxX, x - spacing)
        }
        return (CGSize(width: maxX, height: y + rowHeight), origins)
    }
}

/// Evidence chips and the verified seal.
struct EvidenceChipsView: View {
    let model: EvidenceCardModel
    let open: (EvidenceCardModel.Chip) -> Void

    var body: some View {
        if model.chips.isEmpty, model.seal == nil {
            // "Not checked yet" and "checked, nothing supports it" are different facts: never show the second for the first.
            Text(verbatim: model.state == .aiUnchecked ? EvidenceText.notChecked : EvidenceText.noEvidence).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
        } else {
            EvidenceFlow(spacing: DS.Space.xs) {
                ForEach(model.chips) { chip in
                    EvidenceChip(chip.kind, text: chip.text, changedSinceVerification: chip.changedSinceVerified) { open(chip) }
                }
                if let seal = model.seal {
                    HStack(spacing: DS.Space.xxs) {
                        DS.Symbol.Validity.verified.image.font(Font.ds.caption).foregroundStyle(Color.ds.validityVerified)
                        Text(verbatim: EvidenceText.verifiedSeal(commit: seal.commit))
                            .font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                    }
                    .frame(height: DS.Metric.evidenceChipHeight)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(EvidenceText.lastVerified(date: seal.date, commit: seal.commit, actor: seal.actor))
                }
            }
        }
    }
}

/// The mini-diff: a signal glyph in the margin, the text in primary mono. Colour only reinforces the glyph.
struct EvidenceMiniDiff: View {
    let change: EvidenceCardModel.Change

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            if !change.heading.isEmpty {
                Text(verbatim: change.heading).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            ForEach(Array(change.removed.enumerated()), id: \.offset) { _, line in
                row(glyph: "−", tint: Color.ds.signalAct, text: line, word: EvidenceText.removed)
            }
            ForEach(Array(change.added.enumerated()), id: \.offset) { _, line in
                row(glyph: "+", tint: Color.ds.signalOk, text: line, word: EvidenceText.added)
            }
        }
    }

    private func row(glyph: String, tint: Color, text: String, word: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: glyph).font(Font.ds.captionMono.weight(.semibold)).foregroundStyle(tint)
                .frame(width: 10, alignment: .center)
            Text(verbatim: text).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(word): \(text)")
    }
}

/// The AI read: always the hypothesis grammar, a dashed border and the sparkles mark (APP_DESIGN 4.1.1).
struct EvidenceAIRead: View {
    let read: EvidenceCardModel.AIRead

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            DSHypothesisMark(model: read.model, promptVersion: read.promptVersion, date: read.date)
            Text(verbatim: read.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(DS.Space.s)
        .frame(maxWidth: .infinity, alignment: .leading)
        .overlay { DSBasisStroke(.hypothesis, cornerRadius: DS.Radius.m) }
        .accessibilityElement(children: .combine)
    }
}

/// One action button: the key cap, then the title.
struct EvidenceActionButton: View {
    let title: String
    let key: String
    let enabled: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: DS.Space.xsPlus) {
                Text(verbatim: key).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                    .padding(.horizontal, DS.Space.xs)
                    .overlay { RoundedRectangle(cornerRadius: DS.Radius.xs).stroke(Color.ds.separatorStrong, lineWidth: DS.Metric.hairline) }
                Text(verbatim: title).font(Font.ds.caption).foregroundStyle(Color.ds.labelPrimary)
            }
            .padding(.horizontal, DS.Space.s)
            .frame(height: 24)
            .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.s))
            .contentShape(RoundedRectangle(cornerRadius: DS.Radius.s))
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.5)
        .accessibilityLabel(EvidenceText.actionKey(key, title: title))
        .accessibilityInputLabels([title])
    }
}

/// The action row shared by the card and the popover. Answers come from the claim's own mapping.
struct EvidenceActionRow: View {
    private let reading = ReaderWordingReading()
    let model: EvidenceCardModel
    let controller: EvidenceCardController?
    let busy: Bool

    var body: some View {
        EvidenceFlow(spacing: DS.Space.xsPlus) {
            ForEach(model.actions, id: \.self) { action in
                EvidenceActionButton(title: action.localizedTitle, key: action.keyLetter, enabled: !busy) {
                    Task { await controller?.perform(action) }
                }
            }
            if model.canCopyFixPrompt {
                EvidenceActionButton(title: reading.wording.copyForAI, key: EvidenceKey.copyFixPrompt.letter, enabled: !busy) {
                    Task { await controller?.copyFixPrompt() }
                }
            }
            if model.codeChip != nil {
                EvidenceActionButton(title: EvidenceText.openCode, key: "⌘E", enabled: true) { controller?.openCode() }
                    .keyboardShortcut("e", modifiers: .command)
            }
        }
    }
}

/// "⋯ Record as refuted…" and what it means for agents.
struct EvidenceRefuteEntry: View {
    private let reading = ReaderWordingReading()
    let model: EvidenceCardModel
    let controller: EvidenceCardController?

    var body: some View {
        if model.canRecordRefuted {
            Button { controller?.recordRefuted() } label: {
                HStack(spacing: DS.Space.s) {
                    Image(systemName: "ellipsis").font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    Text(verbatim: EvidenceText.recordRefuted).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
            }
            .buttonStyle(.plain)
            .help(reading.wording.recordRefutedNote)
            .accessibilityLabel(EvidenceText.recordRefuted)
            .accessibilityHint(reading.wording.recordRefutedNote)
            .accessibilityInputLabels([EvidenceText.recordRefuted])
        }
    }
}

/// Why, by whom and when a refuted claim was refuted.
struct EvidenceRefutation: View {
    let refutation: EvidenceCardModel.Refutation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Text(verbatim: EvidenceText.refutedHeading).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.signalAct)
            Text(verbatim: refutation.reason).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            if let correct = refutation.correctStatement, !correct.isEmpty {
                Text(verbatim: EvidenceText.correctStatement(correct)).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Text(verbatim: EvidenceText.refutedBy(actor: refutation.actor, date: refutation.date))
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
        }
        .accessibilityElement(children: .combine)
    }
}
