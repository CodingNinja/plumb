import PlumbDesign
@testable import PlumbRender
import SwiftUI

// Verify mode, the whole reader window (b2-21 mockup; design/verify-mode.md section 4): the claim list, the document with
// the current claim highlighted in place, and the check panel.

struct VerifyModeScreenMock: View {
    enum Variant { case main, evidence, refute }

    var variant: Variant = .main
    var progress = VerifyMockProgress()

    private var current: Int { variant == .refute ? VerifyMockFixture.calibration : VerifyMockFixture.current }

    var body: some View {
        VerifyMockWindow {
            VerifyModeToolbarMock(progress: progress)
        } content: {
            HStack(spacing: 0) {
                VerifyModeListMock(current: current, progress: progress)
                Rectangle().fill(Color.ds.separator).frame(width: DS.Metric.hairline)
                VerifyModeDocumentMock(current: current)
                    .overlay(alignment: .top) {
                        if variant == .evidence {
                            VerifyModeCodePeekMock()
                                .padding(.top, DS.Space.xxxl + DS.Space.xl)
                        }
                    }
                Rectangle().fill(Color.ds.separator).frame(width: DS.Metric.hairline)
                Group {
                    if variant == .refute {
                        VerifyModeRefutePanelMock()
                    } else {
                        VerifyModePanelMock(evidenceFocused: variant == .evidence)
                    }
                }
                .frame(width: 440)
            }
        }
    }
}

/// Title, the commit being checked, the progress, Pause and Finish.
struct VerifyModeToolbarMock: View {
    let progress: VerifyMockProgress

    var body: some View {
        HStack(spacing: DS.Space.l) {
            Image(systemName: "sidebar.left")
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
                .padding(.leading, DS.Space.s)
            VStack(alignment: .leading, spacing: 0) {
                Text(verbatim: VerifyMockFixture.documentTitle)
                    .font(Font.ds.title3)
                    .foregroundStyle(Color.ds.labelPrimary)
                Text(verbatim: "Verifying · main @ a83f21d")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            .fixedSize()
            Spacer()
            HStack(spacing: DS.Space.m) {
                Text(verbatim: "\(progress.checked) of \(progress.total) checked")
                    .font(Font.ds.callout.monospacedDigit())
                    .foregroundStyle(Color.ds.labelPrimary)
                ProgressView(value: Double(progress.checked), total: Double(progress.total))
                    .progressViewStyle(.linear)
                    .frame(width: 160)
                    .accessibilityLabel(Text(verbatim: "\(progress.checked) of \(progress.total) claims checked"))
            }
            Spacer()
            VerifyMockToolbarButton(title: "Pause", symbol: "pause")
            VerifyMockToolbarButton(title: "Finish…", prominent: progress.checked == progress.total)
        }
    }
}

// MARK: The claim list

struct VerifyModeListMock: View {
    let current: Int
    let progress: VerifyMockProgress

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Picker(selection: .constant(2)) {
                Text(verbatim: "To Check").tag(0)
                Text(verbatim: "Checked").tag(1)
                Text(verbatim: "All").tag(2)
            } label: {
                Text(verbatim: "Show")
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(.horizontal, DS.Space.m)
            .padding(.vertical, DS.Space.m)
            VStack(alignment: .leading, spacing: DS.Space.s) {
                ForEach(VerifyMockFixture.groups) { group in
                    VerifyModeGroupMock(group: group, current: current)
                }
            }
            .padding(.horizontal, DS.Space.s)
            .frame(maxHeight: .infinity, alignment: .top)
            .layoutPriority(-1)
            .clipped()
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            VerifyModeTalliesMock(progress: progress)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(width: 280)
        .background(Color.ds.bgWindow)
    }
}

struct VerifyModeGroupMock: View {
    let group: VerifyMockGroup
    let current: Int

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            HStack {
                VerifyMockSectionTitle(title: group.title, count: group.count)
                Spacer()
                if group.acceptsAll {
                    Button("Accept All…") {}
                        .controlSize(.small)
                        .help("Review these claims in a list, then mark them correct together.")
                }
            }
            .padding(.horizontal, DS.Space.s)
            .padding(.top, DS.Space.xsPlus)
            ForEach(group.claims) { claim in
                VerifyModeRowMock(claim: claim, selected: claim.id == current)
            }
            if group.more > 0 {
                Text(verbatim: "\(group.more) more")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .padding(.leading, DS.Space.xxl - DS.Space.xxs)
                    .padding(.vertical, DS.Space.xxs)
            }
        }
    }
}

struct VerifyModeRowMock: View {
    let claim: VerifyMockClaim
    let selected: Bool

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            ClaimMarker(claim.state)
                .frame(width: 14)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: claim.text)
                    .font(Font.ds.body)
                    .foregroundStyle(selected ? Color.white : (claim.verdict == nil ? Color.ds.labelPrimary : Color.ds.labelSecondary))
                    .lineLimit(2)
                Text(verbatim: claim.place)
                    .font(Font.ds.caption)
                    .foregroundStyle(selected ? Color.white.opacity(0.8) : Color.ds.labelTertiary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let verdict = claim.verdict {
                ZStack(alignment: .bottomTrailing) {
                    VerifyMockVerdictGlyph(verdict: verdict, onAccent: selected)
                    if claim.bulk {
                        Image(systemName: "square.stack.fill")
                            .font(Font.ds.badge)
                            .foregroundStyle(Color.ds.labelTertiary)
                            .offset(x: DS.Space.xs, y: DS.Space.xs)
                            .help("Accepted in bulk")
                    }
                }
            }
        }
        .padding(.horizontal, DS.Space.s)
        .padding(.vertical, DS.Space.xsPlus)
        .background {
            if selected {
                RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous).fill(Color.ds.accent)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityValue(Text(verbatim: claim.verdict?.word ?? "Not decided"))
    }
}

/// The footer: verdict tallies and what is left.
struct VerifyModeTalliesMock: View {
    let progress: VerifyMockProgress

    var body: some View {
        HStack(spacing: DS.Space.m) {
            tally(.correct, progress.correct)
            tally(.wrong, progress.wrong)
            tally(.outdated, progress.outdated)
            tally(.notAClaim, progress.notAClaim)
            tally(.unsure, progress.unsure)
            Spacer()
            Text(verbatim: "\(progress.toCheck) to check")
                .font(Font.ds.caption)
                .fixedSize()
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .padding(.horizontal, DS.Space.l)
        .frame(height: 36)
    }

    private func tally(_ verdict: VerifyMockVerdict, _ count: Int) -> some View {
        HStack(spacing: DS.Space.xxs) {
            Image(systemName: verdict.symbol)
                .font(Font.ds.caption)
                .foregroundStyle(verdict.tint)
            Text(count, format: .number)
                .font(Font.ds.caption.monospacedDigit())
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .help("\(verdict.word): \(count)")
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(verdict.word): \(count)"))
    }
}

// MARK: The document

struct VerifyModeDocumentMock: View {
    let current: Int
    private let typography = DSReaderTypography()

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
                .padding(.bottom, DS.Space.l)
            ForEach(VerifyMockFixture.blocks(current: current)) { block in
                switch block {
                case let .heading(text, level):
                    Text(verbatim: text)
                        .font(Font(typography.font(level == 2 ? .h2 : .h3)))
                        .foregroundStyle(Color.ds.readerText)
                        .padding(.leading, DS.Reader.gutter)
                        .padding(.top, level == 2 ? DS.Space.xl : DS.Space.l)
                        .padding(.bottom, DS.Space.s)
                case let .paragraph(runs, gutter, _):
                    paragraph(runs, gutter: gutter)
                }
            }
        }
        .frame(width: DS.Reader.measure + DS.Reader.gutter, alignment: .leading)
        .padding(.top, DS.Space.xl)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(Color.ds.bgReader)
        .clipped()
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: "ARCHITECTURE")
                .font(Font.ds.badge)
                .foregroundStyle(Color.ds.intentReference)
            Text(verbatim: VerifyMockFixture.documentTitle)
                .font(Font.ds.pageTitle)
                .foregroundStyle(Color.ds.readerText)
            Text(verbatim: "\(VerifyMockFixture.path) · main · 3,120 words")
                .font(Font.ds.captionMono)
                .foregroundStyle(Color.ds.labelTertiary)
            HStack(spacing: DS.Space.xs) {
                ValidityMark(.drifted)
                Text(verbatim: "Verified 2 Nov · a83f21d · code changed since")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .padding(.leading, DS.Reader.gutter)
    }

    private func paragraph(_ runs: [VerifyMockRun], gutter: VerifyMockGutter) -> some View {
        let isCurrent = runs.contains { $0.claim == current }
        return HStack(alignment: .top, spacing: 0) {
            ZStack(alignment: .topLeading) {
                gutterMark(gutter)
                    .frame(width: DS.Reader.gutter - DS.Space.s, alignment: .center)
                    .padding(.top, DS.Space.xxs)
            }
            .frame(width: DS.Reader.gutter - DS.Space.xxs, alignment: .leading)
            Rectangle()
                .fill(isCurrent ? Color.ds.accent : Color.clear)
                .frame(width: DS.Space.xxs)
                .padding(.trailing, DS.Space.s)
            Text(attributed(runs))
                .font(Font(typography.font(.body)))
                .foregroundStyle(Color.ds.readerText)
                .lineSpacing(typography.spec(.body).lineHeight - typography.spec(.body).size * 1.2)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.bottom, DS.Space.m)
    }

    @ViewBuilder private func gutterMark(_ gutter: VerifyMockGutter) -> some View {
        switch gutter {
        case .none:
            EmptyView()
        case .current:
            Image(systemName: "arrowtriangle.right.fill")
                .font(Font.ds.badge)
                .foregroundStyle(Color.ds.accent)
                .accessibilityLabel(Text(verbatim: "Current claim"))
        case let .claim(state):
            ClaimMarker(state)
        case let .verdict(verdict):
            Image(systemName: verdict.symbol)
                .font(Font.ds.caption.weight(.semibold))
                .foregroundStyle(verdict.tint)
        }
    }

    private func attributed(_ runs: [VerifyMockRun]) -> AttributedString {
        var result = AttributedString()
        for run in runs {
            var piece = AttributedString(run.text)
            if run.code {
                piece.font = Font(typography.font(.inlineCode))
                piece.foregroundColor = Color.ds.syntaxType
            }
            if let claim = run.claim, claim == current {
                piece.backgroundColor = Color.ds.accent.opacity(0.18)
            }
            result += piece
        }
        return result
    }
}
