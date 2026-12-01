import PlumbDesign
import SwiftUI

/// The window's toolbar (APP_DESIGN 4.2): back and forward, the breadcrumb, the Scope pill, the Lens menu and the
/// inspector toggle. System toolbar only: no `.toolbarBackground`, no hand-applied glass, and no prominent action
/// (Today has none; the screens that have one add it themselves). Search lives in Search/ (qa-10).
struct WindowToolbar: ToolbarContent {
    let window: WindowModel
    let sidebar: SidebarModel
    let scope: ScopeModel
    let kind: WindowDestinationKind

    var body: some ToolbarContent {
        ToolbarItemGroup(placement: .navigation) {
            Button { window.goBack() } label: {
                Label { Text(ShellText.window("window.back")) } icon: { Image(systemName: "chevron.backward") }
            }
            // The Go menu owns ⌘[ and ⌘] (APP-09); the tooltip names the key.
            .disabled(!window.canGoBack)
            .help(Text(ShellText.window("window.back.help")))
            Button { window.goForward() } label: {
                Label { Text(ShellText.window("window.forward")) } icon: { Image(systemName: "chevron.forward") }
            }
            .disabled(!window.canGoForward)
            .help(Text(ShellText.window("window.forward.help")))
        }
        // The one place that says where you are (the window title and subtitle are hidden: ShellWindowRoot). Text, so no glass
        // capsule round it.
        ToolbarItem(placement: .navigation) {
            BreadcrumbView(window: window, sidebar: sidebar)
        }
        .sharedBackgroundVisibility(.hidden)
        ToolbarSpacer(.fixed, placement: .primaryAction)
        ToolbarItemGroup(placement: .primaryAction) {
            ScopePill(model: scope)
            LensMenu(window: window)
        }
        if kind.providesInspector {
            ToolbarSpacer(.fixed, placement: .primaryAction)
            ToolbarItem(placement: .primaryAction) {
                Button { window.toggleInspector() } label: {
                    Label {
                        Text(ShellText.window(window.inspectorVisible ? "window.inspector.hide" : "window.inspector.show"))
                    } icon: { Image(systemName: "sidebar.trailing") }
                }
                // The View menu owns ⌥⌘I (APP-09).
                .help(Text(ShellText.window(window.inspectorVisible ? "window.inspector.hide.help" : "window.inspector.show.help")))
            }
        }
    }
}

/// The breadcrumb: each segment is a link to where it names; the last one is the current place.
struct BreadcrumbView: View {
    let window: WindowModel
    let sidebar: SidebarModel

    /// A folder segment opens its page with the place you came from chosen (as ⌘↑ does); any other segment just opens.
    private func open(_ segment: BreadcrumbSegment) {
        // Inside a drill the segments of this page go up within it: the collection to its overview, the open item to the
        // item (the same moves Back plays in reverse).
        if window.isDrilledIn, segment.destination == window.destination {
            window.leaveDrill(to: segment.drill)
            return
        }
        guard segment.select != nil, window.isAvailable(segment.destination) else {
            window.show(segment.destination)
            return
        }
        window.open(WindowRoute(repo: window.route.repo, scope: window.route.scope, destination: segment.destination, select: segment.select))
    }

    var body: some View {
        let segments = Breadcrumb.segments(for: window, repoName: sidebar.currentRepo?.name) {
            String(localized: sidebar.row(for: $0).title)
        }
        HStack(spacing: 2) {
            ForEach(Array(Breadcrumb.items(segments).enumerated()), id: \.element.id) { index, item in
                if index > 0 {
                    Image(systemName: "chevron.right").font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                        .accessibilityHidden(true)
                }
                switch item {
                case let .segment(segment): view(of: segment)
                case let .folded(hidden): foldedMenu(hidden)
                }
            }
        }
        .lineLimit(1)
        // Wide enough to read "repo > page" in full at a normal window width; the ends middle-truncate before the
        // controls beside it would be pushed into the overflow.
        .frame(minWidth: 120, idealWidth: 240, maxWidth: 520, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.window("window.breadcrumb.label")))
    }

    @ViewBuilder private func view(of segment: BreadcrumbSegment) -> some View {
        if segment.isCurrent {
            // Where you are: the one label that is not a link, in the heavier weight a window title has.
            Text(verbatim: segment.title)
                .font(.ds.body.weight(.semibold))
                .foregroundStyle(Color.ds.labelPrimary)
                .truncationMode(.middle)
                .padding(.horizontal, 6)
                .accessibilityLabel(Text(ShellText.window("window.breadcrumb.current \(segment.title)")))
        } else if !segment.siblings.isEmpty {
            siblingsMenu(segment)
        } else {
            Button { open(segment) } label: {
                Text(verbatim: segment.title).font(.ds.body).truncationMode(.middle)
            }
            .buttonStyle(BreadcrumbLinkStyle())
            .help(Text(ShellText.window("window.breadcrumb.open \(segment.title)")))
        }
    }

    /// The collection's segment while the narrow list is hidden: a click goes back to the overview, and the arrow lists the
    /// siblings (a pick shows that one) and brings the list back.
    private func siblingsMenu(_ segment: BreadcrumbSegment) -> some View {
        Menu {
            ForEach(segment.siblings, id: \.key) { sibling in
                Toggle(isOn: Binding(get: { sibling.key == window.route.drill?.item }, set: { _ in window.selectDrill(sibling.key) })) {
                    Text(verbatim: sibling.title)
                }
            }
            Divider()
            Button { window.toggleDrillColumn() } label: { Text(ShellText.window("window.breadcrumb.show_list \(segment.title)")) }
        } label: {
            Text(verbatim: segment.title).font(.ds.body).truncationMode(.middle)
        } primaryAction: {
            open(segment)
        }
        .menuStyle(.button)
        .buttonStyle(BreadcrumbLinkStyle())
        .fixedSize()
        .help(Text(ShellText.window("window.breadcrumb.siblings.help \(segment.title)")))
        .accessibilityLabel(Text(ShellText.window("window.breadcrumb.siblings.label \(segment.title)")))
    }

    /// The folders the path folded away, each one a link, nearest the top first.
    private func foldedMenu(_ hidden: [BreadcrumbSegment]) -> some View {
        Menu {
            ForEach(hidden) { segment in
                Button { open(segment) } label: { Text(verbatim: segment.title) }
            }
        } label: {
            Text(verbatim: "\u{2026}").font(.ds.body)
        }
        .menuStyle(.button)
        .buttonStyle(BreadcrumbLinkStyle())
        .menuIndicator(.hidden)
        .fixedSize()
        .help(Text(ShellText.window("window.breadcrumb.folded.help")))
        .accessibilityLabel(Text(ShellText.window("window.breadcrumb.folded.label")))
    }
}

/// A breadcrumb link: quiet text that gets a soft capsule under the pointer, so it reads as clickable (as Finder's
/// path bar and Safari's tab bar do) without drawing a button.
private struct BreadcrumbLinkStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        Label(configuration: configuration)
    }

    private struct Label: View {
        let configuration: ButtonStyleConfiguration
        @State private var hovering = false

        var body: some View {
            configuration.label
                .foregroundStyle(Color.ds.labelSecondary)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(Color.primary.opacity(configuration.isPressed ? 0.14 : (hovering ? 0.08 : 0))))
                .contentShape(Capsule())
                .onHover { hovering = $0 }
        }
    }
}

/// The Lens menu. Build is the only lens, so it is the only choice; the choice is the window's and becomes the
/// device default for new windows.
struct LensMenu: View {
    let window: WindowModel

    var body: some View {
        Menu {
            Picker(selection: Binding(get: { window.lensID }, set: { window.setLens($0) })) {
                Text(LensCatalog.build.title).tag(LensCatalog.build.id)
            } label: {
                Text(ShellText.window("window.lens.label"))
            }
            .pickerStyle(.inline)
        } label: {
            Text(ShellText.window("window.lens.menu \(String(localized: LensCatalog.build.title))"))
        }
        .menuIndicator(.visible)
    }
}
