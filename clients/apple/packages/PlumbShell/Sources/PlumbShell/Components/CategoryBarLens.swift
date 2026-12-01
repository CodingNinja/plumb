import SwiftUI

/// What View > Category acts on: the lens bar of the page in the key window, its capsules and the one selected.
struct LensTarget {
    let items: [CategoryItem]
    let selection: String
    let select: @MainActor (String) -> Void
}

extension FocusedValues {
    @Entry var lensTarget: LensTarget?
}

extension ShellText {
    /// Lens bar strings live in `Resources/Lenses.xcstrings`, with the other lens words.
    static func lensBar(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "Lenses")
    }
}

/// A list page's top: its large title, a one-line count subtitle, the filter and "more" buttons at the trailing edge,
/// and the capsule lenses below, as above Mail's message list. One component for Findings, Decisions, Ideas and
/// Systems so they read as one product (design/product-pages.md section 3).
struct LensHeader<Trailing: View>: View {
    let title: LocalizedStringResource
    let subtitle: String
    let items: [CategoryItem]
    @Binding var selection: String
    var horizontalPadding: CGFloat = 20
    @ViewBuilder let trailing: () -> Trailing

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            ListHeader(title: Text(title), subtitle: Text(verbatim: subtitle)) { trailing() }
            CategoryBar(items, selection: $selection)
        }
        .padding(.horizontal, horizontalPadding)
        .padding(.top, 12)
        .padding(.bottom, 12)
    }
}

extension View {
    /// Makes this page's lenses reachable from View > Category (⌃⌥1 to ⌃⌥6) while its window is in front.
    func lensTarget(_ items: [CategoryItem], selection: Binding<String>) -> some View {
        focusedSceneValue(\.lensTarget, LensTarget(items: items, selection: selection.wrappedValue) { selection.wrappedValue = $0 })
    }
}

/// View > Category: one item per lens of the page in front, ⌃⌥1 to ⌃⌥6 (⌘1 to ⌘9 open the sidebar rows and ⌥⌘1 to
/// ⌥⌘3 are the view). Dimmed on pages with no lenses. Every page with lenses, Documents included, uses this one menu.
public struct LensViewMenuItems: View {
    @FocusedValue(\.lensTarget) private var target

    public init() {}

    public var body: some View {
        Menu {
            ForEach(Array((target?.items ?? []).prefix(6).enumerated()), id: \.element.id) { index, item in
                Toggle(isOn: Binding(get: { target?.selection == item.id }, set: { _ in target?.select(item.id) })) {
                    Text(verbatim: item.title)
                }
                .keyboardShortcut(KeyEquivalent(Character(String(index + 1))), modifiers: [.control, .option])
            }
        } label: {
            Text(ShellText.lensBar("lensbar.menu"))
        }
        .disabled(target == nil)
    }
}
