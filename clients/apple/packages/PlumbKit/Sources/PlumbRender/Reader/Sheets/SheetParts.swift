import PlumbClient
import PlumbDesign
import SwiftUI

/// The inline error of a sheet: the sentence plumbd's message key resolves to, and Try Again where trying again can
/// help (APP_DESIGN 4.5.24: what happened and what to do next). The message key is never shown; it stays in the
/// accessibility identifier for tests.
struct SheetErrorLine: View {
    let error: ReaderError
    /// Tries the failed step again; nil where the sheet's own button already does.
    var retry: (@MainActor () -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: "exclamationmark.triangle")
                    .foregroundStyle(Color.ds.signalAct)
                    .accessibilityHidden(true)
                Text(verbatim: error.message)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            if let retry {
                Button { retry() } label: { Text("sheet.tryAgain", tableName: "ReaderSheets", bundle: .module) }
                    .padding(.leading, DS.Space.xl)
                    .accessibilityIdentifier("sheet.tryAgain")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("sheet.error")
    }
}

/// The Cancel and confirm pair. The confirm button is the sheet's single prominent action (identifier `ds.prominent`; a second identifier would replace it) and answers Return; Cancel
/// answers Escape.
struct SheetButtons: View {
    let confirmTitle: String
    let canConfirm: Bool
    let cancel: @MainActor () -> Void
    let confirm: @MainActor () -> Void

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Spacer(minLength: 0)
            Button { cancel() } label: { Text("sheet.cancel", tableName: "ReaderSheets", bundle: .module) }
                .keyboardShortcut(.cancelAction)
                .accessibilityIdentifier("sheet.cancel")
            Button { confirm() } label: { Text(verbatim: confirmTitle) }
                .dsProminent()
                .keyboardShortcut(.defaultAction)
                .disabled(!canConfirm)
        }
    }
}

/// A caption-weight label above a field.
struct SheetFieldLabel: View {
    let key: LocalizedStringKey

    var body: some View {
        Text(key, tableName: "ReaderSheets", bundle: .module)
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
    }
}

/// A static caption while a draft loads (never a spinner, APP_DESIGN 4.5.24).
struct SheetLoading: View {
    let key: LocalizedStringKey

    var body: some View {
        Text(key, tableName: "ReaderSheets", bundle: .module)
            .font(Font.ds.callout)
            .foregroundStyle(Color.ds.labelTertiary)
            .frame(maxWidth: .infinity, minHeight: 80)
    }
}

private struct ReaderSheetMaxHeightKey: EnvironmentKey {
    static let defaultValue: CGFloat = 640
}

extension EnvironmentValues {
    /// The tallest a reader sheet may be: the chrome sets it from its window's height so a sheet never outgrows its
    /// parent window (HIG sheets). The sheet's list scrolls inside whatever this leaves.
    var readerSheetMaxHeight: CGFloat {
        get { self[ReaderSheetMaxHeightKey.self] }
        set { self[ReaderSheetMaxHeightKey.self] = newValue }
    }
}

/// Where a sheet's parts landed, in the sheet's own coordinate space; tests read it to prove the footer is in view.
struct SheetLayoutReport: Equatable {
    var sheet: CGRect = .zero
    var content: CGRect = .zero
    var footer: CGRect = .zero
}

private struct SheetLayoutProbeKey: EnvironmentKey {
    static let defaultValue: (@MainActor (SheetLayoutReport) -> Void)? = nil
}

extension EnvironmentValues {
    var sheetLayoutProbe: (@MainActor (SheetLayoutReport) -> Void)? {
        get { self[SheetLayoutProbeKey.self] }
        set { self[SheetLayoutProbeKey.self] = newValue }
    }
}

public extension View {
    /// Caps the reader sheets under this view at `height` points (the parent window's height minus a margin).
    func readerSheetMaxHeight(_ height: CGFloat) -> some View {
        environment(\.readerSheetMaxHeight, height)
    }
}

private let sheetSpaceName = "reader.sheet"

/// The shared layout of a reader sheet: a fixed header, a scrolling content area and a fixed footer with the buttons
/// (HIG sheets; Mail and Finder). The whole sheet is capped to `readerSheetMaxHeight`; content shorter than the cap
/// sizes the sheet to fit, longer content scrolls, and the buttons stay visible either way.
struct SheetScaffold<Content: View>: View {
    /// The header and footer chrome the scroll area must leave room for (title line, divider, button row, padding).
    static var chromeHeight: CGFloat { 120 }

    let title: Text
    let buttons: SheetButtons
    let content: Content
    @Environment(\.readerSheetMaxHeight) private var maxHeight
    @Environment(\.sheetLayoutProbe) private var probe
    @State private var report = SheetLayoutReport()

    init(title: Text, buttons: SheetButtons, @ViewBuilder content: () -> Content) {
        self.title = title
        self.buttons = buttons
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            title
                .font(Font.ds.title3)
                .foregroundStyle(Color.ds.labelPrimary)
                .padding(.horizontal, DS.Space.xl)
                .padding(.top, DS.Space.xl)
                .padding(.bottom, DS.Space.l)
            ScrollView {
                content
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, DS.Space.xl)
                    .padding(.bottom, DS.Space.l)
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(maxHeight: max(120, maxHeight - Self.chromeHeight))
            .accessibilityIdentifier("sheet.content")
            .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(sheetSpaceName)) } action: { report.content = $0 }
            Divider()
            buttons
                .padding(.horizontal, DS.Space.xl)
                .padding(.vertical, DS.Space.l)
                .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(sheetSpaceName)) } action: { report.footer = $0 }
        }
        .frame(width: 560, alignment: .leading)
        .frame(maxHeight: maxHeight)
        .coordinateSpace(name: sheetSpaceName)
        .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(sheetSpaceName)) } action: { report.sheet = $0 }
        .onChange(of: report) { _, new in probe?(new) }
    }
}
