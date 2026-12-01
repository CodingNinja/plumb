import PlumbDesign
@testable import PlumbRender
import SwiftUI

// The sheets and states of Verify mode (b2-21 mockups; design/verify-mode.md 6.6, 7 and 8): the Finish summary, Quick
// verify, and the list and panel states (still indexing, no claims, all checked, conflict at Finish).

// MARK: Finish

/// Finish…: the summary of what will be recorded, over the Verify mode window.
struct VerifyFinishScreenMock: View {
    var body: some View {
        VerifyModeScreenMock(progress: VerifyMockProgress(
            checked: 120, total: 151, correct: 104, wrong: 3, outdated: 7, notAClaim: 6, unsure: 4
        ))
        .overlay(alignment: .top) {
            VerifyFinishSheetMock()
                .padding(.top, DS.Space.xxl + VerifyMockWindowMetrics.toolbarHeight)
        }
    }
}

struct VerifyFinishSheetMock: View {
    var body: some View {
        VerifyMockSheet(width: 580) {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: "Finish verifying “Trim Control”?")
                        .font(Font.ds.title1)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Text(verbatim: "You checked 120 of 151 claims against main @ a83f21d.")
                        .font(Font.ds.body)
                        .foregroundStyle(Color.ds.labelSecondary)
                }
                VStack(spacing: 0) {
                    outcome(.correct, 104, "Verified. Plumb tells you if the code they rely on changes.", extra: "12 accepted in bulk")
                    divider
                    outcome(.wrong, 3, "Recorded as wrong. AI agents are told not to repeat them.")
                    divider
                    outcome(.outdated, 7, "Not verified: the text needs an edit.", toggle: "Add a reminder to Today")
                    divider
                    outcome(.notAClaim, 6, "Plumb won't treat these as claims again.")
                    divider
                    outcome(.unsure, 4, "Left unchecked, with your notes.")
                    divider
                    leftOver
                }
                .background(Color.ds.bgContent, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
                .overlay { RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous).strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: "The document will show")
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                    HStack(spacing: DS.Space.xsPlus) {
                        Image(systemName: "checkmark.seal.fill")
                            .foregroundStyle(Color.ds.validityVerified)
                        Text(verbatim: "Verified 120 of 151 claims · 27 Nov · by you")
                            .font(Font.ds.bodyEmph)
                            .foregroundStyle(Color.ds.labelPrimary)
                    }
                    .accessibilityElement(children: .combine)
                }
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: "Note (optional)")
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                    TextField(text: .constant("Checked against the rig capture from 25 Nov.")) {
                        Text(verbatim: "Note")
                    }
                    .textFieldStyle(.roundedBorder)
                }
                VerifyWarningMock(text: "2 cited files have uncommitted changes. Plumb verifies the committed version.")
                VerifyMockSheetButtons(cancel: "Keep Checking", confirm: "Finish")
            }
        }
    }

    private var divider: some View {
        Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline).padding(.leading, DS.Space.xxxl)
    }

    private func outcome(_ verdict: VerifyMockVerdict, _ count: Int, _ consequence: String, extra: String? = nil, toggle: String? = nil) -> some View {
        HStack(alignment: .center, spacing: DS.Space.m) {
            Image(systemName: verdict.symbol)
                .font(Font.ds.title2)
                .foregroundStyle(verdict.tint)
                .frame(width: 24)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack(spacing: DS.Space.xsPlus) {
                    Text(verbatim: verdict.word)
                        .font(Font.ds.bodyEmph)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Text(count, format: .number)
                        .font(Font.ds.bodyEmph.monospacedDigit())
                        .foregroundStyle(Color.ds.labelSecondary)
                    if let extra {
                        Text(verbatim: "· \(extra)")
                            .font(Font.ds.callout)
                            .foregroundStyle(Color.ds.labelTertiary)
                    }
                }
                Text(verbatim: consequence)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            Spacer()
            if let toggle {
                Toggle(isOn: .constant(true)) {
                    Text(verbatim: toggle)
                        .font(Font.ds.callout)
                }
                .toggleStyle(.switch)
                .controlSize(.mini)
            }
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .accessibilityElement(children: .combine)
    }

    private var leftOver: some View {
        HStack(alignment: .center, spacing: DS.Space.m) {
            Image(systemName: "circle.dashed")
                .font(Font.ds.title2)
                .foregroundStyle(Color.ds.labelTertiary)
                .frame(width: 24)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack(spacing: DS.Space.xsPlus) {
                    Text(verbatim: "Not checked")
                        .font(Font.ds.bodyEmph)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Text(27, format: .number)
                        .font(Font.ds.bodyEmph.monospacedDigit())
                        .foregroundStyle(Color.ds.labelSecondary)
                }
                Text(verbatim: "Left as they are. You can check them later.")
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            Spacer()
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .accessibilityElement(children: .combine)
    }
}

struct VerifyWarningMock: View {
    let text: String

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Image(systemName: "exclamationmark.triangle.fill")
                .foregroundStyle(Color.ds.signalWatch)
            Text(verbatim: text)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }
}

// MARK: Quick verify

/// The reader window (not in Verify mode) with the Quick verify sheet.
struct VerifyQuickScreenMock: View {
    var body: some View {
        VerifyMockWindow {
            HStack(spacing: DS.Space.l) {
                Image(systemName: "sidebar.left")
                    .font(Font.ds.body)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .padding(.leading, DS.Space.s)
                Text(verbatim: VerifyMockFixture.documentTitle)
                    .font(Font.ds.title3)
                    .foregroundStyle(Color.ds.labelPrimary)
                Spacer()
                Picker(selection: .constant(0)) {
                    Text(verbatim: "Rendered").tag(0)
                    Text(verbatim: "Source").tag(1)
                    Text(verbatim: "Changes").tag(2)
                } label: {
                    Text(verbatim: "Mode")
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(width: 240)
                Spacer()
                VerifyMockToolbarButton(title: "", symbol: "rectangle.split.2x1")
                VerifyMockToolbarButton(title: "Open", symbol: "square.and.pencil")
                VerifyMockToolbarButton(title: "Verify", symbol: "checkmark.seal", prominent: true, menu: true)
            }
        } content: {
            VerifyModeDocumentMock(current: 0)
                .overlay(alignment: .top) {
                    VerifyQuickSheetMock()
                }
        }
    }
}

struct VerifyQuickSheetMock: View {
    var body: some View {
        VerifyMockSheet(width: 620) {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: "Verify “Trim Control”")
                        .font(Font.ds.title1)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Text(verbatim: "You're confirming this document is correct as of main @ a83f21d.")
                        .font(Font.ds.body)
                        .foregroundStyle(Color.ds.labelPrimary)
                }
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    VerifyMockSectionTitle(title: "Since you last verified (2 Nov)")
                    change("arrow.triangle.2.circlepath", Color.ds.signalWatch, "Section 3.2 Position broadcast changed (2 lines)", link: "Show Changes")
                    change("doc.text", Color.ds.signalWatch, "trim_broadcast.cpp changed yesterday (9f0e2b1, Sam Lee)", link: "Show")
                    change("arrow.up.circle", Color.ds.signalWatch, "1 claim is stated more firmly than its source", link: nil)
                }
                HStack(spacing: DS.Space.m) {
                    Image(systemName: "list.bullet.rectangle.portrait")
                        .font(Font.ds.title2)
                        .foregroundStyle(Color.ds.accent)
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(verbatim: "3 claims need a closer look.")
                            .font(Font.ds.bodyEmph)
                            .foregroundStyle(Color.ds.labelPrimary)
                        Text(verbatim: "Their code changed or they say more than their source. Check them one at a time.")
                            .font(Font.ds.callout)
                            .foregroundStyle(Color.ds.labelSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer()
                    Button("Verify Claim by Claim…") {}
                        .controlSize(.large)
                }
                .padding(DS.Space.m)
                .background(Color.ds.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
                .overlay { RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous).strokeBorder(Color.ds.accent.opacity(0.25), lineWidth: 1) }
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Image(systemName: "chevron.right")
                        .font(Font.ds.badge)
                        .foregroundStyle(Color.ds.labelTertiary)
                    Text(verbatim: "Plumb will remember the 12 files, 3 functions and 4 values this document relies on, so it can tell you when they change.")
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: "Note (optional)")
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                    TextField(text: .constant("")) {
                        Text(verbatim: "Note")
                    }
                    .textFieldStyle(.roundedBorder)
                }
                VerifyWarningMock(text: "2 cited files have uncommitted changes. Plumb verifies the committed version.")
                VerifyMockSheetButtons(cancel: "Cancel", confirm: "Verify")
            }
        }
    }

    private func change(_ symbol: String, _ tint: Color, _ text: String, link: String?) -> some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: symbol)
                .font(Font.ds.callout)
                .foregroundStyle(tint)
                .frame(width: 18)
            Text(verbatim: text)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
            Spacer()
            if let link {
                Button(link) {}
                    .buttonStyle(.link)
                    .font(Font.ds.callout)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

// MARK: States

/// Four states side by side: still indexing, no claims, every claim checked, a conflict at Finish.
struct VerifyStatesBoardMock: View {
    var body: some View {
        VStack(spacing: DS.Space.xl) {
            HStack(alignment: .top, spacing: DS.Space.xl) {
                tile("Still indexing") { indexing }
                tile("No claims to check") { noClaims }
            }
            HStack(alignment: .top, spacing: DS.Space.xl) {
                tile("Every claim checked") { allDone }
                tile("Verified meanwhile in another window") { conflict }
            }
        }
        .padding(DS.Space.xxl)
        .background(Color.ds.bgSunken)
    }

    private func tile(_ caption: String, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: caption)
                .font(Font.ds.sectionLabel)
                .foregroundStyle(Color.ds.labelSecondary)
            content()
                .frame(width: 520, height: 320)
                .background(Color.ds.bgContent, in: RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
                .clipShape(RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
                .overlay { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous).strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
                .dsElevation(.e1, in: RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
        }
    }

    private var indexing: some View {
        HStack(spacing: 0) {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Image(systemName: "hourglass")
                        .foregroundStyle(Color.ds.labelSecondary)
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        Text(verbatim: "Plumb is still reading this repository (412 of 2,300 files). More claims may appear.")
                            .font(Font.ds.callout)
                            .foregroundStyle(Color.ds.labelPrimary)
                            .fixedSize(horizontal: false, vertical: true)
                        ProgressView(value: 412, total: 2300)
                            .progressViewStyle(.linear)
                    }
                }
                .padding(DS.Space.s)
                .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous))
                VerifyMockSectionTitle(title: "Changed since last verified", count: 1)
                VerifyModeRowMock(claim: VerifyMockFixture.groups[0].claims[0], selected: true)
                VerifyMockSectionTitle(title: "Numbers, names and paths", count: 18)
                VerifyModeRowMock(claim: VerifyMockFixture.groups[3].claims[0], selected: false)
                VerifyModeRowMock(claim: VerifyMockFixture.groups[3].claims[1], selected: false)
                Spacer()
            }
            .padding(DS.Space.m)
            .frame(width: 300)
            .background(Color.ds.bgWindow)
            VStack(alignment: .center, spacing: DS.Space.m) {
                Spacer()
                VerifyMockToolbarButton(title: "Finish…", disabled: true)
                Text(verbatim: "Finish when Plumb has finished reading.")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .multilineTextAlignment(.center)
                Spacer()
            }
            .frame(maxWidth: .infinity)
        }
    }

    private var noClaims: some View {
        VStack(spacing: DS.Space.m) {
            Image(systemName: "text.badge.checkmark")
                .font(.largeTitle)
                .symbolRenderingMode(.hierarchical)
                .foregroundStyle(Color.ds.labelTertiary)
            Text(verbatim: "Nothing to check claim by claim")
                .font(Font.ds.headline.weight(.semibold))
                .foregroundStyle(Color.ds.labelPrimary)
            Text(verbatim: "This document doesn't state anything Plumb can check, like a file, a name in the code or a number. Verify it once you've read it.")
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 360)
                .fixedSize(horizontal: false, vertical: true)
            Button("Quick Verify…") {}
                .controlSize(.large)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var allDone: some View {
        VStack(spacing: DS.Space.m) {
            Image(systemName: "checkmark.seal.fill")
                .font(.largeTitle)
                .symbolRenderingMode(.hierarchical)
                .foregroundStyle(Color.ds.validityVerified)
            Text(verbatim: "Every claim is checked")
                .font(Font.ds.headline.weight(.semibold))
                .foregroundStyle(Color.ds.labelPrimary)
            Text(verbatim: "151 of 151: 140 correct, 4 wrong, 5 outdated, 2 not claims.")
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
            HStack(spacing: DS.Space.m) {
                Button("Review Decisions") {}
                    .controlSize(.large)
                Button("Finish…") {}
                    .controlSize(.large)
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var conflict: some View {
        VStack(alignment: .center, spacing: DS.Space.m) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.largeTitle)
                .symbolRenderingMode(.multicolor)
            Text(verbatim: "“Trim Control” was verified in another window 5 minutes ago.")
                .font(Font.ds.title3)
                .foregroundStyle(Color.ds.labelPrimary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            Text(verbatim: "That review checked 120 claims. Your 38 decisions can be added to it; 2 claims were decided differently, and you'll choose for those.")
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            VStack(spacing: DS.Space.s) {
                Button {} label: {
                    Text(verbatim: "Add My Decisions").frame(maxWidth: .infinity)
                }
                .controlSize(.large)
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
                Button {} label: {
                    Text(verbatim: "Review Differences…").frame(maxWidth: .infinity)
                }
                .controlSize(.large)
                Button {} label: {
                    Text(verbatim: "Cancel").frame(maxWidth: .infinity)
                }
                .controlSize(.large)
            }
            .frame(width: 240)
        }
        .padding(DS.Space.xl)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

