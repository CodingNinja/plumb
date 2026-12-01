import PlumbDesign
@testable import PlumbRender
import SwiftUI

// The check panel of Verify mode (b2-21 mockup; design/verify-mode.md 4.4 and 6.3): the claim, why it's here, the
// evidence Plumb found with a code peek and blame, other documents, a repository search and the verdict bar; and the
// inline "Mark as Wrong" form.

struct VerifyModePanelMock: View {
    var evidenceFocused = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VerifyPanelHeaderMock(
                position: 39, state: .evidenceChanged, stateWord: "Code changed",
                claim: "The engine broadcasts trim position at 10 Hz using CAN identifier 0x1F201.",
                why: "The code it cites changed yesterday, after you verified it on 2 Nov.",
                whySymbol: "exclamationmark.triangle.fill", whyTint: Color.ds.signalWatch
            )
            VStack(alignment: .leading, spacing: DS.Space.l) {
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    VerifyMockSectionTitle(title: "Evidence", count: 3)
                    VerifyEvidencePeekMock(focused: evidenceFocused)
                    VerifyEvidenceRowMock(
                        symbol: "textformat.abc", title: "\"0x1F201\"", detail: "Found in trim_broadcast.cpp:39",
                        status: "Unchanged since 2 Nov", changed: false
                    )
                    VerifyEvidenceRowMock(
                        symbol: "gearshape", title: "engine_config.yaml:12", detail: "trimHz: 20",
                        status: "Added yesterday", changed: true
                    )
                }
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    VerifyMockSectionTitle(title: "Other documents")
                    VerifyOtherDocMock(
                        agrees: false, path: "CAN_PROTOCOL.md:88",
                        quote: "Trim position (0x1F201) is sent at 20 Hz."
                    )
                    VerifyOtherDocMock(agrees: true, path: "README.md:14", quote: "The engine broadcasts trim at 10 Hz.")
                }
                VerifySearchMock()
            }
            .padding(DS.Space.l)
            .frame(maxHeight: .infinity, alignment: .top)
            .clipped()
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            VerifyVerdictBarMock()
        }
        .background(Color.ds.bgContent)
    }
}

/// Claim number and state, the claim in New York italic, and the one-line reason it ranks here.
struct VerifyPanelHeaderMock: View {
    let position: Int
    let state: DSClaimState
    let stateWord: String
    let claim: String
    let why: String
    let whySymbol: String
    let whyTint: Color

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            HStack {
                Text(verbatim: "CLAIM \(position) OF 151")
                    .font(Font.ds.sectionLabel.monospacedDigit())
                    .foregroundStyle(Color.ds.labelSecondary)
                Spacer()
                VerifyMockStatePill(state: state, word: stateWord)
            }
            Text(verbatim: "“\(claim)”")
                .font(Font.ds.headline.italic())
                .foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: whySymbol)
                    .font(Font.ds.caption)
                    .foregroundStyle(whyTint)
                Text(verbatim: why)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(DS.Space.s)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(whyTint.opacity(0.1), in: RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous))
            .accessibilityElement(children: .combine)
            .accessibilityLabel(Text(verbatim: "Why it's here: \(why)"))
        }
        .padding(DS.Space.l)
    }
}

/// The first changed evidence, expanded: the cited lines with their age, the change since last verified, and the commit.
struct VerifyEvidencePeekMock: View {
    var focused = false
    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous) }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: "chevron.down")
                    .font(Font.ds.badge)
                    .foregroundStyle(Color.ds.labelTertiary)
                Image(systemName: "doc.text")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                Text(verbatim: "trim_broadcast.cpp:40")
                    .font(Font.ds.captionMono.weight(.medium))
                    .foregroundStyle(Color.ds.labelPrimary)
                Spacer()
                Circle().fill(Color.ds.signalWatch).frame(width: 6, height: 6)
                Text(verbatim: "Changed yesterday")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            .padding(.horizontal, DS.Space.s)
            .padding(.vertical, DS.Space.xsPlus)
            VStack(alignment: .leading, spacing: 0) {
                ForEach(VerifyMockFixture.panelLines) { line in
                    VerifyCodeLineMock(line: line, blame: .age)
                }
            }
            .padding(.vertical, DS.Space.xs)
            .background(Color.ds.bgContent)
            HStack(spacing: DS.Space.xsPlus) {
                Image(systemName: "arrow.triangle.branch")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                Text(verbatim: "9f0e2b1")
                    .font(Font.ds.captionMono)
                    .foregroundStyle(Color.ds.accent)
                Text(verbatim: "Make trim broadcast rate configurable · Sam Lee · yesterday")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
            }
            .padding(.horizontal, DS.Space.s)
            .padding(.vertical, DS.Space.xsPlus)
        }
        .background(Color.ds.bgSunken, in: shape)
        .overlay {
            shape.strokeBorder(focused ? Color.ds.accent : Color.ds.separator, lineWidth: focused ? 2 : DS.Metric.hairline)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(verbatim: "Evidence: trim_broadcast.cpp line 40, changed yesterday"))
    }
}

/// One code line: number, blame (age, or commit + author + age), the change sign, the code.
struct VerifyCodeLineMock: View {
    enum Blame { case age, full }
    let line: VerifyMockCodeLine
    let blame: Blame

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Text(verbatim: line.number.map(String.init) ?? "")
                .frame(width: 22, alignment: .trailing)
                .foregroundStyle(Color.ds.labelTertiary)
            switch blame {
            case .age:
                Text(verbatim: line.code.isEmpty ? "" : line.age)
                    .frame(width: 30, alignment: .leading)
                    .foregroundStyle(line.change == .added ? Color.ds.signalWatch : Color.ds.labelTertiary)
            case .full:
                Text(verbatim: line.code.isEmpty ? "" : line.commit)
                    .frame(width: 56, alignment: .leading)
                    .foregroundStyle(line.change == .none ? Color.ds.labelTertiary : Color.ds.accent)
                Text(verbatim: line.code.isEmpty ? "" : line.author)
                    .frame(width: 76, alignment: .leading)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .lineLimit(1)
                Text(verbatim: line.code.isEmpty ? "" : line.age)
                    .frame(width: 36, alignment: .leading)
                    .foregroundStyle(line.change == .added ? Color.ds.signalWatch : Color.ds.labelTertiary)
            }
            Text(verbatim: sign)
                .frame(width: 8)
                .foregroundStyle(signTint)
            Text(verbatim: line.code)
                .foregroundStyle(line.change == .removed ? Color.ds.labelSecondary : Color.ds.labelPrimary)
                .strikethrough(line.change == .removed, color: Color.ds.labelTertiary)
                .lineLimit(1)
            Spacer(minLength: 0)
        }
        .font(Font.ds.captionMono)
        .padding(.horizontal, DS.Space.s)
        .frame(height: 18)
        .background(background)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: spoken))
    }

    private var sign: String {
        switch line.change {
        case .none: ""
        case .removed: "−"
        case .added: "+"
        }
    }

    private var signTint: Color {
        line.change == .removed ? Color.ds.signalAct : Color.ds.signalOk
    }

    private var background: Color {
        switch line.change {
        case .none: Color.clear
        case .removed: Color.ds.signalAct.opacity(0.1)
        case .added: Color.ds.signalOk.opacity(0.12)
        }
    }

    private var spoken: String {
        let prefix = switch line.change {
        case .none: ""
        case .removed: "Removed: "
        case .added: "Added: "
        }
        return "\(prefix)line \(line.number.map(String.init) ?? ""), \(line.code). \(line.author), \(line.age)"
    }
}

/// A collapsed evidence item.
struct VerifyEvidenceRowMock: View {
    let symbol: String
    let title: String
    let detail: String
    let status: String
    let changed: Bool

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: "chevron.right")
                .font(Font.ds.badge)
                .foregroundStyle(Color.ds.labelTertiary)
            Image(systemName: symbol)
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
                .frame(width: 14)
            VStack(alignment: .leading, spacing: 0) {
                Text(verbatim: title)
                    .font(Font.ds.captionMono.weight(.medium))
                    .foregroundStyle(Color.ds.labelPrimary)
                Text(verbatim: detail)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(1)
            }
            Spacer()
            if changed {
                Circle().fill(Color.ds.signalWatch).frame(width: 6, height: 6)
            }
            Text(verbatim: status)
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .padding(.horizontal, DS.Space.s)
        .padding(.vertical, DS.Space.xsPlus)
        .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
        .accessibilityElement(children: .combine)
    }
}

/// Another document making the same claim, with the same or a different value.
struct VerifyOtherDocMock: View {
    let agrees: Bool
    let path: String
    let quote: String

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Image(systemName: agrees ? "equal.circle" : "exclamationmark.circle.fill")
                .font(Font.ds.callout)
                .foregroundStyle(agrees ? Color.ds.labelSecondary : Color.ds.signalAct)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack {
                    Text(verbatim: path)
                        .font(Font.ds.captionMono.weight(.medium))
                        .foregroundStyle(Color.ds.accent)
                    Spacer()
                    Text(verbatim: agrees ? "Agrees" : "Says otherwise")
                        .font(Font.ds.caption.weight(.medium))
                        .foregroundStyle(agrees ? Color.ds.labelSecondary : Color.ds.signalAct)
                }
                Text(verbatim: "“\(quote)”")
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .padding(.horizontal, DS.Space.s)
        .accessibilityElement(children: .combine)
    }
}

/// Search the repository, prefilled with the claim's checkable tokens.
struct VerifySearchMock: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            VerifyMockSectionTitle(title: "Search the repository")
            HStack(spacing: DS.Space.xsPlus) {
                Image(systemName: "magnifyingglass")
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                token("10 Hz")
                token("0x1F201")
                Spacer()
                Text(verbatim: "⇧⌘F")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
            }
            .padding(.horizontal, DS.Space.s)
            .frame(height: 28)
            .background(Color.ds.bgContent, in: RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous))
            .overlay { RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous).strokeBorder(Color.ds.separatorStrong, lineWidth: DS.Metric.hairline) }
            Text(verbatim: "3 matches in 2 files")
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelTertiary)
            result("src/trim/trim_broadcast.cpp:39", "kTrimFrameId = 0x1F201;")
            result("tools/can/decode.py:212", "0x1F201: \"trim position\",")
        }
    }

    private func token(_ text: String) -> some View {
        Text(verbatim: text)
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelPrimary)
            .padding(.horizontal, DS.Space.xsPlus)
            .frame(height: 18)
            .background(Color.ds.accent.opacity(0.16), in: RoundedRectangle(cornerRadius: DS.Radius.xs, style: .continuous))
    }

    private func result(_ path: String, _ code: String) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(verbatim: path)
                .font(Font.ds.captionMono.weight(.medium))
                .foregroundStyle(Color.ds.accent)
            Text(verbatim: code)
                .font(Font.ds.captionMono)
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .padding(.leading, DS.Space.s)
    }
}

/// The verdicts: three primary answers, three secondary, each with its key.
struct VerifyVerdictBarMock: View {
    var body: some View {
        VStack(spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                primary(.correct)
                primary(.wrong)
                primary(.outdated)
            }
            HStack(spacing: DS.Space.l) {
                secondary(.notAClaim)
                secondary(.skip)
                secondary(.unsure)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(DS.Space.l)
        .background(Color.ds.bgWindow)
    }

    private func primary(_ verdict: VerifyMockVerdict) -> some View {
        Button {} label: {
            HStack(spacing: DS.Space.xsPlus) {
                Image(systemName: verdict.symbol)
                    .foregroundStyle(verdict.tint)
                Text(verbatim: verdict.title)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize()
                Spacer(minLength: DS.Space.xxs)
                VerifyMockKeyCap(key: verdict.key)
            }
            .font(Font.ds.bodyEmph)
            .frame(maxWidth: .infinity)
        }
        .controlSize(.large)
        .help(verdict.help)
    }

    private func secondary(_ verdict: VerifyMockVerdict) -> some View {
        Button {} label: {
            HStack(spacing: DS.Space.xs) {
                Image(systemName: verdict.symbol)
                    .foregroundStyle(verdict.tint)
                Text(verbatim: verdict.title)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize()
                VerifyMockKeyCap(key: verdict.key)
            }
            .font(Font.ds.callout)
        }
        .buttonStyle(.borderless)
        .help(verdict.help)
    }
}

// MARK: Refute inline

/// X on a claim stated more firmly than its source: the verdict bar becomes the "Mark as Wrong" form; the evidence stays.
struct VerifyModeRefutePanelMock: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VerifyPanelHeaderMock(
                position: 4, state: .certaintyEscalation, stateWord: "Firmer than its source",
                claim: "Calibration values persist in NVRAM slot 3.",
                why: "TRIM_CAL.md:49, which this repeats, only says “probably slot 3”.",
                whySymbol: "arrow.up.circle.fill", whyTint: Color.ds.signalWatch
            )
            VStack(alignment: .leading, spacing: DS.Space.s) {
                VerifyMockSectionTitle(title: "Evidence", count: 2)
                VerifyEvidenceRowMock(
                    symbol: "doc.text", title: "TRIM_CAL.md:49", detail: "“…probably kept in NVRAM slot 3 (unconfirmed).”",
                    status: "Hedged", changed: false
                )
                VerifyEvidenceRowMock(
                    symbol: "textformat.abc", title: "\"slot 3\"", detail: "Not found anywhere in the code",
                    status: "Missing", changed: true
                )
            }
            .padding(.horizontal, DS.Space.l)
            .frame(maxHeight: .infinity, alignment: .top)
            .clipped()
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            VerifyRefuteFormMock()
        }
        .background(Color.ds.bgContent)
    }
}

struct VerifyRefuteFormMock: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: VerifyMockVerdict.wrong.symbol)
                    .foregroundStyle(Color.ds.signalAct)
                Text(verbatim: "Mark as wrong")
                    .font(Font.ds.title3)
                    .foregroundStyle(Color.ds.labelPrimary)
            }
            field("What's actually true? (optional)", text: "Nobody has confirmed where calibration is stored.")
            field("Why is it wrong?", text: "No code writes slot 3; TRIM_CAL.md only guessed it.")
            HStack(spacing: DS.Space.xsPlus) {
                Image(systemName: "chevron.right")
                    .font(Font.ds.badge)
                    .foregroundStyle(Color.ds.labelTertiary)
                Text(verbatim: "Matches statements like this")
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                Text(verbatim: "calibration values · persist in · NVRAM slot 3")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .lineLimit(1)
            }
            Text(verbatim: "Plumb tells AI agents this is wrong, and flags documents that repeat it. Nothing is recorded until you finish.")
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
            VerifyMockSheetButtons(cancel: "Cancel", confirm: "Mark as Wrong")
        }
        .padding(DS.Space.l)
        .background(Color.ds.bgWindow)
    }

    private func field(_ label: String, text: String) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: label)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
            TextField(text: .constant(text), axis: .vertical) {
                Text(verbatim: label)
            }
            .textFieldStyle(.roundedBorder)
            .lineLimit(1 ... 2)
            .font(Font.ds.body)
        }
    }
}

// MARK: The large peek (Space)

/// Space on the code evidence: the whole function with full blame, the change since last verified, and Open in Editor.
struct VerifyModeCodePeekMock: View {
    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: DS.Space.m) {
                Image(systemName: "doc.text")
                    .font(Font.ds.title2)
                    .foregroundStyle(Color.ds.labelSecondary)
                VStack(alignment: .leading, spacing: 0) {
                    Text(verbatim: "trim_broadcast.cpp")
                        .font(Font.ds.title3)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Text(verbatim: "src/trim/trim_broadcast.cpp · lines 34–47 · working tree")
                        .font(Font.ds.caption)
                        .foregroundStyle(Color.ds.labelSecondary)
                }
                Spacer()
                Button("Show Commit") {}
                    .controlSize(.regular)
                Button {} label: {
                    HStack(spacing: DS.Space.xs) {
                        Text(verbatim: "Open in Editor")
                        Text(verbatim: "⌥⌘E").foregroundStyle(Color.ds.labelTertiary)
                    }
                }
                .controlSize(.regular)
            }
            .padding(DS.Space.l)
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Circle().fill(Color.ds.signalWatch).frame(width: 6, height: 6)
                Text(verbatim: "Changed since you verified on 2 Nov: 1 commit.")
                    .font(Font.ds.callout.weight(.medium))
                    .foregroundStyle(Color.ds.labelPrimary)
                Text(verbatim: "9f0e2b1 Make trim broadcast rate configurable · Sam Lee · yesterday")
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(1)
            }
            .padding(.horizontal, DS.Space.l)
            .padding(.bottom, DS.Space.m)
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            VStack(alignment: .leading, spacing: 0) {
                ForEach(VerifyMockFixture.codeLines) { line in
                    VerifyCodeLineMock(line: line, blame: .full)
                }
            }
            .padding(.vertical, DS.Space.s)
            .background(Color.ds.bgContent)
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            HStack(spacing: DS.Space.xs) {
                Text(verbatim: "Cited by this claim: lines 39–41")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                Spacer()
                VerifyMockKeyCap(key: "Space")
                Text(verbatim: "Close")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
            }
            .padding(.horizontal, DS.Space.l)
            .padding(.vertical, DS.Space.s)
        }
        .frame(width: 660)
        .background(Color.ds.bgRaised, in: shape)
        .clipShape(shape)
        .overlay { shape.strokeBorder(Color.ds.separatorStrong, lineWidth: DS.Metric.hairline) }
        .dsElevation(.e3, in: shape)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(verbatim: "Evidence: trim_broadcast.cpp, lines 34 to 47"))
    }
}
