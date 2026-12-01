import Foundation
import Observation
import PlumbClient

/// What the person has pointed at or picked on the map: a system or one connection (both by position in the layout).
enum MapSelection: Hashable, Sendable {
    case system(Int)
    case connection(Int)
}

/// Keeps the last few pictures so coming back to the map (or switching views and back) shows the same one at once.
/// The key is the content of the answer, never the clock, so a new picture is only worked out when the systems or
/// connections changed.
private actor MapLayoutCache {
    static let shared = MapLayoutCache()
    private var entries: [(key: Int, layout: MapLayout)] = []

    func layout(for result: SystemsGraphResult) async -> MapLayout {
        var hasher = Hasher()
        for system in result.systems { hasher.combine(system.key); hasher.combine(system.title) }
        for edge in result.edges {
            hasher.combine(edge.from); hasher.combine(edge.to); hasher.combine(edge.count); hasher.combine(edge.label)
            hasher.combine(edge.evidence.count)
        }
        let key = hasher.finalize()
        if let hit = entries.first(where: { $0.key == key }) { return hit.layout }
        let systems = result.systems, edges = result.edges
        let made = await Task.detached(priority: .userInitiated) { MapLayoutEngine.layout(systems: systems, edges: edges) }.value
        entries.insert((key, made), at: 0)
        if entries.count > 3 { entries.removeLast() }
        return made
    }
}

/// The map's state: what the answer was, the picture, and what is selected. The answer is fetched once; the picture
/// is worked out off the main thread and cached; selection and zoom never re-run either.
@MainActor @Observable
final class SystemsMapModel {
    enum Phase {
        case loading
        case failed(ShellError)
        case notComputed(String)
        case noConnections(String)
        case ready(Ready)
    }

    struct Ready {
        var layout: MapLayout
        /// Weaker connections the backend left out because there were too many.
        var moreEdges: Int
    }

    private(set) var phase: Phase = .loading
    var selection: MapSelection?
    private(set) var hover: MapSelection?
    private(set) var panelHovered = false
    /// Where the map was zoomed and shifted when the person went into a system, so Back returns to the same view. The
    /// model outlives the map's view (the Systems screen owns it); nothing watches this value, so it never redraws.
    @ObservationIgnored var savedViewport: MapViewport?

    private let scope: Scope
    private let provider: (any SystemsGraphProviding)?
    private var hoverClear: Task<Void, Never>?

    var repoID: String { scope.repoID }

    init(scope: Scope, backend: any ShellBackend) {
        self.scope = scope
        provider = backend as? any SystemsGraphProviding
    }

    var layout: MapLayout? {
        if case let .ready(ready) = phase { ready.layout } else { nil }
    }

    /// What the map lights up: what is picked, else what the pointer is over.
    var focus: MapSelection? { selection ?? hover }

    /// What the side panel shows: what is picked, else the line the pointer is over (a system under the pointer
    /// only lights up; its panel opens when it is picked, so the panel doesn't flicker as the pointer crosses).
    var panelFocus: MapSelection? {
        if let selection { return selection }
        if case .connection = hover { return hover }
        return nil
    }

    func load() async {
        guard let provider else {
            phase = .failed(.connectionLost)
            return
        }
        if case .failed = phase { phase = .loading }
        do {
            let result = try await provider.systemsGraph(SystemsGraphParams(scope: scope))
            try Task.checkCancellation()
            switch result.state {
            case "not_computed":
                phase = .notComputed(result.stateText)
            case _ where result.edges.isEmpty:
                phase = .noConnections(result.stateText)
            default:
                let layout = await MapLayoutCache.shared.layout(for: result)
                try Task.checkCancellation()
                let previous = self.layout
                if previous?.nodes.map(\.key) != layout.nodes.map(\.key) || previous?.edges.count != layout.edges.count {
                    selection = nil
                    hover = nil
                }
                phase = .ready(Ready(layout: layout, moreEdges: Int(result.moreEdges)))
            }
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            phase = .failed(error)
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }

    // MARK: Pointer

    /// The pointer is over something (or nothing). Leaving a line keeps its panel for a moment so the pointer can
    /// travel to the panel and open one of the documents in it.
    func pointerOver(_ target: MapSelection?) {
        if let target {
            hoverClear?.cancel()
            hoverClear = nil
            if hover != target { hover = target }
        } else if hover != nil, hoverClear == nil {
            hoverClear = Task { [weak self] in
                try? await Task.sleep(for: .milliseconds(450))
                guard let self else { return }
                hoverClear = nil
                guard !Task.isCancelled, !panelHovered else { return }
                hover = nil
            }
        }
    }

    func panelHover(_ inside: Bool) {
        panelHovered = inside
        if inside {
            hoverClear?.cancel()
            hoverClear = nil
        } else {
            pointerOver(nil)
        }
    }

    /// Closes what is open: first the picked thing, then the hovered one.
    func dismiss() {
        if selection != nil { selection = nil } else { hover = nil }
    }
}
