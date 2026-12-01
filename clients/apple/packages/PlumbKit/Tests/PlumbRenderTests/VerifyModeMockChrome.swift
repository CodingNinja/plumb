import AppKit
import PlumbDesign
@testable import PlumbRender
import SwiftUI

// Window chrome for the Verify mode mockups (b2-21): a macOS 26 document window drawn statically so the renders show the
// whole screen. The real mode uses the reader window's own NSToolbar and split view; only the content is new.

enum VerifyMockWindowMetrics {
    static let toolbarHeight: CGFloat = 52
}

/// A document window: traffic lights, a unified toolbar row, and the content under it.
struct VerifyMockWindow<Toolbar: View, Content: View>: View {
    private let toolbar: Toolbar
    private let content: Content

    init(@ViewBuilder toolbar: () -> Toolbar, @ViewBuilder content: () -> Content) {
        self.toolbar = toolbar()
        self.content = content()
    }

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l + DS.Space.xxs, style: .continuous) }

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: DS.Space.l) {
                VerifyMockTrafficLights()
                toolbar
            }
            .padding(.horizontal, DS.Space.l)
            .frame(height: VerifyMockWindowMetrics.toolbarHeight)
            .frame(maxWidth: .infinity)
            .background(Color.ds.bgWindow)
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            content
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(Color.ds.bgContent)
        .clipShape(shape)
        .overlay { shape.strokeBorder(Color.ds.separatorStrong, lineWidth: DS.Metric.hairline) }
        .dsElevation(.e3, in: shape)
        .padding(DS.Space.xxl)
        .background(Color.ds.bgSunken)
    }
}

struct VerifyMockTrafficLights: View {
    var body: some View {
        HStack(spacing: DS.Space.s) {
            Circle().fill(Color(nsColor: .systemRed))
            Circle().fill(Color(nsColor: .systemYellow))
            Circle().fill(Color(nsColor: .systemGreen))
        }
        .frame(width: 52, height: 12)
        .accessibilityHidden(true)
    }
}

/// A toolbar button as macOS 26 draws it (a capsule; prominent = accent fill). The real toolbar uses system items.
struct VerifyMockToolbarButton: View {
    let title: String
    var symbol: String?
    var prominent = false
    var menu = false
    var disabled = false

    var body: some View {
        HStack(spacing: DS.Space.xsPlus) {
            if let symbol {
                Image(systemName: symbol)
            }
            if !title.isEmpty {
                Text(verbatim: title)
            }
            if menu {
                Image(systemName: "chevron.down").font(Font.ds.badge)
            }
        }
        .font(Font.ds.bodyEmph)
        .foregroundStyle(prominent ? Color.white : (disabled ? Color.ds.labelTertiary : Color.ds.labelPrimary))
        .padding(.horizontal, DS.Space.m)
        .frame(height: 30)
        .background {
            Capsule().fill(prominent ? Color.ds.accent : Color.ds.bgRaised)
        }
        .overlay {
            if !prominent {
                Capsule().strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline)
            }
        }
        .dsElevation(.e1, in: Capsule())
    }
}

/// The key that answers a button, drawn like a menu's shortcut hint.
struct VerifyMockKeyCap: View {
    let key: String
    var onAccent = false

    var body: some View {
        Text(verbatim: key)
            .font(Font.ds.badge.monospaced())
            .foregroundStyle(onAccent ? Color.white.opacity(0.85) : Color.ds.labelSecondary)
            .frame(minWidth: 16, minHeight: 16)
            .padding(.horizontal, DS.Space.xxs)
            .background {
                RoundedRectangle(cornerRadius: DS.Radius.xs, style: .continuous)
                    .strokeBorder(onAccent ? Color.white.opacity(0.5) : Color.ds.separatorStrong, lineWidth: 1)
            }
            .accessibilityHidden(true)
    }
}

/// A small uppercase section title with an optional count.
struct VerifyMockSectionTitle: View {
    let title: String
    var count: Int?

    var body: some View {
        HStack(spacing: DS.Space.xs) {
            Text(verbatim: title.uppercased())
                .font(Font.ds.sectionLabel)
                .foregroundStyle(Color.ds.labelSecondary)
            if let count {
                Text(count, format: .number)
                    .font(Font.ds.sectionLabel.monospacedDigit())
                    .foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .accessibilityAddTraits(.isHeader)
    }
}

/// A pill with a marker and a word (claim state in the panel header).
struct VerifyMockStatePill: View {
    let state: DSClaimState
    let word: String

    var body: some View {
        HStack(spacing: DS.Space.xs) {
            ClaimMarker(state)
            Text(verbatim: word)
                .font(Font.ds.caption.weight(.medium))
                .foregroundStyle(Color.ds.labelPrimary)
        }
        .padding(.horizontal, DS.Space.s)
        .frame(height: 22)
        .background(Capsule().fill(Color.ds.bgSunken))
    }
}

/// The verdict glyph in a list row or the gutter.
struct VerifyMockVerdictGlyph: View {
    let verdict: VerifyMockVerdict
    var onAccent = false

    var body: some View {
        Image(systemName: verdict.symbol)
            .font(Font.ds.callout.weight(.semibold))
            .foregroundStyle(onAccent ? Color.white : verdict.tint)
            .accessibilityLabel(Text(verbatim: verdict.word))
    }
}

/// A sheet attached under the toolbar (macOS sheets drop from the title bar and don't dim the window).
struct VerifyMockSheet<Content: View>: View {
    let width: CGFloat
    private let content: Content

    init(width: CGFloat, @ViewBuilder content: () -> Content) {
        self.width = width
        self.content = content()
    }

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.xl, style: .continuous) }

    var body: some View {
        content
            .padding(DS.Space.xl)
            .frame(width: width, alignment: .leading)
            .background(Color.ds.bgRaised, in: shape)
            .overlay { shape.strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
            .dsElevation(.e3, in: shape)
    }
}

/// The button row of a sheet: secondary then the default (prominent) button, trailing.
struct VerifyMockSheetButtons: View {
    let cancel: String
    let confirm: String
    var confirmEnabled = true

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Spacer()
            Button(cancel) {}
                .controlSize(.large)
                .keyboardShortcut(.cancelAction)
            Button(confirm) {}
                .controlSize(.large)
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
                .disabled(!confirmEnabled)
        }
    }
}
