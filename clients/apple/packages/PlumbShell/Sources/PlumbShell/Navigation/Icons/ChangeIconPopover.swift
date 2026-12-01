import SwiftUI

// "Change Icon…" (design/ideas.drill-in-navigation.md §7): a popover with a search field and a grid of the curated
// symbols, like Reminders' list icons. Click or Return picks; Esc closes without a change; "Use Automatic Icon" goes
// back to the icon Plumb picks. Both changes undo with ⌘Z (the store registers them with the window's undo manager).

extension EnvironmentValues {
    /// The icons of the current window's repository. Nil until a host provides it (nav-04 injects it).
    @Entry public var systemIconStore: SystemIconStore?
}

/// A system's icon beside its name: monochrome, never alone, and hidden from VoiceOver because the name beside it
/// already says what the row is (the picker is where each symbol is spoken).
public struct SystemIconImage: View {
    private let symbol: CuratedSymbol.ID

    public init(_ symbol: CuratedSymbol.ID) {
        self.symbol = symbol
    }

    public var body: some View {
        Image(systemName: symbol)
            .symbolRenderingMode(.monochrome)
            .foregroundStyle(.secondary)
            .accessibilityHidden(true)
    }
}

extension View {
    /// Presents "Change Icon…" for one system. `systems` are its siblings (so "Use Automatic Icon" avoids their symbols).
    /// The caller's context menu, row action menu and Edit menu item only set `isPresented`.
    public func changeIconPopover(
        isPresented: Binding<Bool>, system: SystemIconInput, among systems: [SystemIconInput], repoID: String,
        store: SystemIconStore, arrowEdge: Edge = .bottom
    ) -> some View {
        modifier(
            ChangeIconModifier(
                isPresented: isPresented, system: system, systems: systems, repoID: repoID, store: store, arrowEdge: arrowEdge))
    }
}

private struct ChangeIconModifier: ViewModifier {
    @Binding var isPresented: Bool
    let system: SystemIconInput
    let systems: [SystemIconInput]
    let repoID: String
    let store: SystemIconStore
    let arrowEdge: Edge
    @Environment(\.undoManager) private var undoManager

    func body(content: Content) -> some View {
        content.popover(isPresented: $isPresented, arrowEdge: arrowEdge) {
            ChangeIconPopover(
                systemTitle: system.title,
                current: store.symbol(forSystem: system.key, in: repoID),
                isChosen: store.isChosen(system: system.key, in: repoID),
                onChoose: { [undoManager] symbol in
                    store.choose(symbol, forSystem: system.key, in: repoID, undoManager: undoManager)
                    isPresented = false
                },
                onUseAutomatic: { [undoManager, system, systems] in
                    isPresented = false
                    Task { await store.useAutomatic(for: system, among: systems, in: repoID, undoManager: undoManager) }
                },
                onCancel: { isPresented = false })
        }
    }
}

/// The picker itself: also usable on its own (previews, a sheet).
public struct ChangeIconPopover: View {
    let systemTitle: String
    let current: CuratedSymbol.ID
    let isChosen: Bool
    let symbols: [CuratedSymbol]
    let onChoose: (CuratedSymbol.ID) -> Void
    let onUseAutomatic: () -> Void
    let onCancel: () -> Void

    @State private var query = ""
    @State private var highlighted: CuratedSymbol.ID?
    @FocusState private var searchFocused: Bool

    private static let columns = 7
    private static let cell: CGFloat = 38

    public init(
        systemTitle: String, current: CuratedSymbol.ID, isChosen: Bool, symbols: [CuratedSymbol] = CuratedSymbols.all,
        onChoose: @escaping (CuratedSymbol.ID) -> Void, onUseAutomatic: @escaping () -> Void, onCancel: @escaping () -> Void
    ) {
        self.systemTitle = systemTitle
        self.current = current
        self.isChosen = isChosen
        self.symbols = symbols
        self.onChoose = onChoose
        self.onUseAutomatic = onUseAutomatic
        self.onCancel = onCancel
    }

    private var results: [CuratedSymbol] { Self.filter(symbols, query: query) }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(SystemIconText.resource("icons.picker.heading \(systemTitle)"))
                .font(.headline)
                .lineLimit(2)
            TextField(SystemIconText.resource("icons.picker.search"), text: $query)
                .textFieldStyle(.roundedBorder)
                .focused($searchFocused)
                .onSubmit { chooseHighlighted() }
                .onKeyPress(keys: [.upArrow, .downArrow, .leftArrow, .rightArrow], phases: [.down, .repeat]) { press in
                    move(press.key)
                }
                .accessibilityLabel(SystemIconText.resource("icons.picker.search"))
            grid
            Divider()
            footer
        }
        .padding(14)
        .frame(width: Self.cell * CGFloat(Self.columns) + 6 * CGFloat(Self.columns - 1) + 28)
        .onExitCommand(perform: onCancel)
        .onAppear {
            highlighted = current
            searchFocused = true
        }
        .onChange(of: query) { highlighted = results.first?.id }
    }

    // MARK: Grid

    @ViewBuilder
    private var grid: some View {
        let shown = results
        if shown.isEmpty {
            VStack(spacing: 4) {
                Text(SystemIconText.resource("icons.picker.empty \(query)"))
                    .font(.body)
                Text(SystemIconText.resource("icons.picker.empty.hint"))
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity, minHeight: 120)
            .accessibilityElement(children: .combine)
        } else {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVGrid(columns: Array(repeating: GridItem(.fixed(Self.cell), spacing: 6), count: Self.columns), spacing: 6) {
                        ForEach(shown) { symbol in cell(symbol) }
                    }
                    .padding(2)
                }
                .frame(height: 248)
                .accessibilityLabel(SystemIconText.resource("icons.picker.grid"))
                .onChange(of: highlighted) { _, id in
                    if let id { proxy.scrollTo(id) }
                }
            }
        }
    }

    private func cell(_ symbol: CuratedSymbol) -> some View {
        let isCurrent = symbol.id == current
        let isHighlighted = symbol.id == highlighted
        let name = symbol.plainName
        return Button {
            onChoose(symbol.id)
        } label: {
            Image(systemName: symbol.id)
                .font(.system(size: 18))
                .foregroundStyle(isCurrent ? AnyShapeStyle(.white) : AnyShapeStyle(.primary))
                .frame(width: Self.cell, height: Self.cell)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(isCurrent ? AnyShapeStyle(Color.accentColor) : AnyShapeStyle(.clear))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .strokeBorder(isHighlighted && !isCurrent ? AnyShapeStyle(.secondary) : AnyShapeStyle(.clear), lineWidth: 2)
                )
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .id(symbol.id)
        .help(name)
        .accessibilityLabel(name)
        .accessibilityValue(isCurrent ? SystemIconText.string("icons.picker.current") : "")
        .accessibilityHint(SystemIconText.string("icons.picker.cell.hint"))
        .accessibilityAddTraits(isCurrent ? .isSelected : [])
    }

    // MARK: Footer

    private var footer: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button(SystemIconText.useAutomaticTitle, action: onUseAutomatic)
                .disabled(!isChosen)
                .help(SystemIconText.resource(isChosen ? "icons.automatic.help" : "icons.automatic.help.already"))
                .accessibilityHint(SystemIconText.resource(isChosen ? "icons.automatic.help" : "icons.automatic.help.already"))
            Text(SystemIconText.resource("icons.picker.footnote"))
                .font(.caption)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    // MARK: Behaviour

    private func chooseHighlighted() {
        guard let id = highlighted ?? results.first?.id else { return }
        onChoose(id)
    }

    private func move(_ key: KeyEquivalent) -> KeyPress.Result {
        let shown = results
        guard !shown.isEmpty else { return .handled }
        // Left and right belong to the text cursor while there is something typed.
        if (key == .leftArrow || key == .rightArrow), !query.isEmpty { return .ignored }
        let index = shown.firstIndex { $0.id == highlighted } ?? 0
        let step: Int =
            switch key {
            case .leftArrow: -1
            case .rightArrow: 1
            case .upArrow: -Self.columns
            default: Self.columns
            }
        highlighted = shown[min(max(index + step, 0), shown.count - 1)].id
        return .handled
    }

    /// Symbols whose plain name or keywords start with every word typed, in list order.
    static func filter(_ symbols: [CuratedSymbol], query: String) -> [CuratedSymbol] {
        let typed = query.lowercased().split(whereSeparator: { !$0.isLetter && !$0.isNumber }).map(String.init)
        guard !typed.isEmpty else { return symbols }
        return symbols.filter { symbol in
            let words = (symbol.plainName.lowercased().split(separator: " ").map(String.init)) + symbol.keywords
            return typed.allSatisfy { word in words.contains { $0.hasPrefix(word) } }
        }
    }
}
