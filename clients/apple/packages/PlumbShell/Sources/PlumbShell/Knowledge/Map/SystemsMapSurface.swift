import PlumbDesign
import SwiftUI

/// The map with its pointer, keyboard and zoom: the canvas, the side panel, and the bar underneath.
/// Zooming and panning change `viewport` only; the layout and the canvas drawing code never re-run for them.
struct SystemsMapSurface: View {
    @Environment(\.wordRegister) private var register
    let model: SystemsMapModel
    let ready: SystemsMapModel.Ready
    let documentOpening: DocumentOpening?
    let open: (String) -> Void

    @State private var viewport = MapViewport()
    @State private var size: CGSize = .zero
    @State private var didFit = false
    @State private var fade = 1.0
    @State private var panBase: CGSize?
    @State private var pinchBase: MapViewport?
    @FocusState private var focused: Bool
    @Environment(\.motionPolicy) private var motionPolicy

    init(model: SystemsMapModel, ready: SystemsMapModel.Ready, documentOpening: DocumentOpening?, open: @escaping (String) -> Void) {
        self.model = model
        self.ready = ready
        self.documentOpening = documentOpening
        self.open = open
        // Back from a system: the zoom and shift the person left it with, not a fresh fit.
        _viewport = State(initialValue: model.savedViewport ?? MapViewport())
        _didFit = State(initialValue: model.savedViewport != nil)
    }

    private var layout: MapLayout { ready.layout }

    var body: some View {
        VStack(spacing: 0) {
            ZStack(alignment: .topTrailing) {
                canvas
                if let panel = model.panelFocus {
                    SystemsMapPanel(
                        selection: panel, layout: layout, documentOpening: documentOpening, repoID: model.repoID,
                        open: open, select: { model.selection = $0; reveal($0) }, close: { model.dismiss() }
                    )
                    .onHover { model.panelHover($0) }
                    .padding(DS.Space.m)
                    .transition(motionPolicy.reduces ? .opacity : .opacity.combined(with: .move(edge: .trailing)))
                }
            }
            .animation(motionPolicy.reduces ? nil : .smooth(duration: 0.2), value: model.panelFocus)
            .onDisappear { model.savedViewport = viewport }
            Divider()
            MapLegend()
            SystemsMapBar(
                moreEdges: ready.moreEdges, zoomIn: { zoomStep(MapViewport.step) },
                zoomOut: { zoomStep(1 / MapViewport.step) }, fit: { fitToWindow() }
            )
        }
    }

    // MARK: Canvas

    private var canvas: some View {
        MapCanvasLayer(
            layout: layout, zoom: viewport.zoom, shiftX: viewport.shift.width, shiftY: viewport.shift.height,
            focus: model.focus, selection: model.selection, hasKeyboardFocus: focused,
            aloneHeading: SystemsMapText.string(register == .plain ? "systems.plain.map.alone.heading" : "systems.map.alone.heading")
        )
        .opacity(fade)
        .overlay(alignment: .topLeading) { openingMark }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.ds.bgContent)
        .background(MapScrollMonitor { location, dx, dy, zoom in scroll(at: location, dx: dx, dy: dy, zoom: zoom) })
        .clipped()
        .contentShape(Rectangle())
        .onGeometryChange(for: CGSize.self) { $0.size } action: { newSize in
            size = newSize
            if !didFit, newSize.width > 0, newSize.height > 0 { fitToWindow(animated: false) }
        }
        .onChange(of: layout.bounds) { fitToWindow(animated: false) }
        .gesture(SpatialTapGesture(count: 2).onEnded { value in
            if case let .system(index)? = hit(at: value.location) {
                model.selection = .system(index)
                open(layout.nodes[index].key)
            }
        })
        .simultaneousGesture(SpatialTapGesture().onEnded { value in
            focused = true
            model.selection = hit(at: value.location)
        })
        .gesture(
            DragGesture(minimumDistance: 4)
                .onChanged { value in
                    let base = panBase ?? viewport.shift
                    panBase = base
                    viewport.shift = CGSize(width: base.width + value.translation.width, height: base.height + value.translation.height)
                }
                .onEnded { _ in panBase = nil }
        )
        .gesture(
            MagnifyGesture()
                .onChanged { value in
                    let base = pinchBase ?? viewport
                    pinchBase = base
                    let anchor = CGPoint(x: value.startAnchor.x * size.width, y: value.startAnchor.y * size.height)
                    viewport = base.zoomed(by: value.magnification, about: anchor)
                }
                .onEnded { _ in pinchBase = nil }
        )
        .onContinuousHover { phase in
            switch phase {
            case let .active(point): model.pointerOver(hit(at: point))
            case .ended: model.pointerOver(nil)
            }
        }
        .help(hoverHelp)
        .focusable()
        .focused($focused)
        .focusEffectDisabled()
        .onKeyPress(phases: [.down, .repeat], action: keyPressed)
        .accessibilityLabel(Text(SystemsMapText.resource(register == .plain
            ? "systems.plain.map.a11y \(layout.nodes.count)" : "systems.map.a11y \(layout.nodes.count)")))
        .accessibilityHint(Text(SystemsMapText.resource(register == .plain ? "systems.plain.map.a11y.hint" : "systems.map.a11y.hint")))
        .accessibilityChildren {
            MapAccessibilityList(layout: layout, selection: model.selection, open: open) { model.selection = .system($0) }
        }
        .background(hiddenZoomShortcuts)
    }

    /// An invisible mark over the picked system's shape. It is where the page flies out of when the system opens
    /// (and back into when the person comes back), so a node flies into its page the way a card does.
    @ViewBuilder private var openingMark: some View {
        if case let .system(index)? = model.selection, layout.nodes.indices.contains(index) {
            let node = layout.nodes[index]
            let origin = viewport.toScreen(node.rect.origin)
            Color.clear
                .frame(width: node.rect.width * viewport.zoom, height: node.rect.height * viewport.zoom)
                .drillSource(node.key)
                .offset(x: origin.x, y: origin.y)
                .allowsHitTesting(false)
                .accessibilityHidden(true)
        }
    }

    /// The tooltip under the pointer: a system's full name, or the connection in words.
    private var hoverHelp: Text {
        switch model.hover {
        case let .system(index)?: Text(verbatim: layout.nodes[index].title)
        case let .connection(index)?: Text(verbatim: layout.edges[index].label)
        case nil: Text(SystemsMapText.resource(register == .plain ? "systems.plain.map.canvas.help" : "systems.map.canvas.help"))
        }
    }

    /// ⌘+ (also typed as ⌘=), ⌘− and ⌘0 while the map is on screen; the bar's buttons show the same ones.
    private var hiddenZoomShortcuts: some View {
        ZStack {
            Button("", action: { zoomStep(MapViewport.step) }).keyboardShortcut("=", modifiers: .command)
            Button("", action: { zoomStep(MapViewport.step) }).keyboardShortcut("+", modifiers: .command)
            Button("", action: { zoomStep(1 / MapViewport.step) }).keyboardShortcut("-", modifiers: .command)
            Button("", action: { fitToWindow() }).keyboardShortcut("0", modifiers: .command)
        }
        .opacity(0).frame(width: 0, height: 0).allowsHitTesting(false).accessibilityHidden(true)
    }

    // MARK: Pointer

    /// What is at a screen point: a system first, else the nearest line within a few points.
    private func hit(at point: CGPoint) -> MapSelection? {
        let mapPoint = viewport.toMap(point)
        if let node = layout.nodes.first(where: { $0.rect.contains(mapPoint) }) { return .system(node.id) }
        let reach = 7 / viewport.zoom
        var best: (id: Int, distance: CGFloat)?
        for edge in layout.edges where edge.box.insetBy(dx: -reach, dy: -reach).contains(mapPoint) {
            let distance = edge.distance(to: mapPoint)
            if distance <= reach, best == nil || distance < best!.distance { best = (edge.id, distance) }
        }
        return best.map { .connection($0.id) }
    }

    private func scroll(at location: CGPoint, dx: CGFloat, dy: CGFloat, zoom: Bool) {
        if zoom {
            viewport = viewport.zoomed(by: exp(dy * 0.01), about: location)
        } else {
            viewport.shift.width += dx
            viewport.shift.height += dy
        }
    }

    // MARK: Zoom

    private func zoomStep(_ factor: CGFloat) {
        let target = viewport.zoomed(by: factor, about: CGPoint(x: size.width / 2, y: size.height / 2))
        move(to: target)
    }

    private func fitToWindow(animated: Bool = true) {
        let target = MapViewport.fitting(layout.bounds, in: size)
        if animated { move(to: target) } else { viewport = target }
        didFit = size.width > 0
    }

    /// Moves the view: a short smooth zoom, or under Reduce Motion a quick cross-fade with no movement.
    private func move(to target: MapViewport) {
        if motionPolicy.reduces {
            Task { @MainActor in
                withAnimation(.easeOut(duration: 0.1)) { fade = 0 }
                try? await Task.sleep(for: .milliseconds(100))
                var transaction = Transaction()
                transaction.disablesAnimations = true
                withTransaction(transaction) { viewport = target }
                withAnimation(.easeIn(duration: 0.12)) { fade = 1 }
            }
        } else {
            withAnimation(.smooth(duration: 0.28)) { viewport = target }
        }
    }

    /// Brings a picked system or line's ends into view (after a key press or a pick from the panel).
    private func reveal(_ selection: MapSelection?) {
        guard size.width > 0 else { return }
        let rect: CGRect
        switch selection {
        case let .system(index)?: rect = layout.nodes[index].rect
        case let .connection(index)?: rect = layout.nodes[layout.edges[index].from].rect.union(layout.nodes[layout.edges[index].to].rect)
        case nil: return
        }
        let target = viewport.revealing(rect, in: size)
        if target != viewport { move(to: target) }
    }

    // MARK: Keyboard

    private func keyPressed(_ press: KeyPress) -> KeyPress.Result {
        let plain = press.modifiers.isDisjoint(with: [.command, .option, .control])
        switch press.key {
        case .escape:
            guard model.focus != nil else { return .ignored }
            model.dismiss()
            return .handled
        case .return:
            guard plain, case let .system(index)? = model.selection else { return .ignored }
            open(layout.nodes[index].key)
            return .handled
        case .tab:
            return step(press.modifiers.contains(.shift) ? -1 : 1)
        case .leftArrow, .rightArrow, .upArrow, .downArrow:
            guard plain else { return .ignored }
            let direction: MapDirection = switch press.key {
            case .leftArrow: .left
            case .rightArrow: .right
            case .upArrow: .up
            default: .down
            }
            return go(direction)
        default:
            return .ignored
        }
    }

    private func current() -> Int? {
        if case let .system(index)? = model.selection { return index }
        return nil
    }

    private func go(_ direction: MapDirection) -> KeyPress.Result {
        guard let first = layout.readingOrder.first else { return .ignored }
        guard let index = current() else {
            pick(first)
            return .handled
        }
        if let next = layout.neighbour(of: index, direction) { pick(next) }
        return .handled
    }

    /// Tab goes to the next system; after the last one it lets the focus leave the map, so Tab never traps anyone.
    private func step(_ delta: Int) -> KeyPress.Result {
        let order = layout.readingOrder
        guard !order.isEmpty else { return .ignored }
        guard let index = current(), let place = order.firstIndex(of: index) else {
            pick(delta > 0 ? order[0] : order[order.count - 1])
            return .handled
        }
        let next = place + delta
        guard order.indices.contains(next) else { return .ignored }
        pick(order[next])
        return .handled
    }

    private func pick(_ index: Int) {
        model.selection = .system(index)
        reveal(.system(index))
        AccessibilityNotification.Announcement(layout.nodes[index].spoken).post()
    }
}

/// VoiceOver's view of the map: one element per system, in reading order, each saying what it connects to.
/// A separate view with plain inputs, so zooming and panning never rebuild it.
struct MapAccessibilityList: View {
    @Environment(\.wordRegister) private var register
    let layout: MapLayout
    let selection: MapSelection?
    let open: (String) -> Void
    let pick: (Int) -> Void

    var body: some View {
        VStack {
            ForEach(layout.readingOrder, id: \.self) { index in
                let node = layout.nodes[index]
                Button { open(node.key) } label: { Text(verbatim: node.title) }
                    .accessibilityLabel(Text(verbatim: node.spoken))
                    .accessibilityHint(Text(SystemsMapText.resource(register == .plain ? "systems.plain.map.node.hint" : "systems.map.node.hint")))
                    .accessibilityAddTraits(selection == .system(index) ? .isSelected : [])
                    .accessibilityAction(named: Text(SystemsMapText.resource("systems.map.node.showConnections"))) { pick(index) }
            }
        }
    }
}
