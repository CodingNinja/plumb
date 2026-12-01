import CoreGraphics
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

/// The Systems map (sys-map): the layout is the same picture every time, the viewport keeps what is under the pointer
/// where it is, and the model says plainly why there is no picture. Pure values: nothing here draws.
private enum MapFixtures {
    static func node(_ key: String, out: Int64 = 0, in inbound: Int64 = 0) -> SystemGraphNode {
        SystemGraphNode(key: key, title: key.uppercased(), connectionsOut: out, connectionsIn: inbound)
    }

    static func edge(_ from: String, _ to: String, count: Int64 = 1) -> SystemGraphEdge {
        SystemGraphEdge(
            from: from, to: to, label: "\(from) refers to \(to)", basis: "doc_links", count: count, strength: 1,
            evidence: [SystemGraphEvidence(kind: "doc_link", text: "docs/\(from).md points to src/\(to)", docPath: "docs/\(from).md")]
        )
    }

    static func nodes(_ keys: [String]) -> [SystemGraphNode] { keys.map { node($0) } }

    static func result(
        systems: [SystemGraphNode], edges: [SystemGraphEdge], state: String = "ready", text: String = "", more: Int64 = 0
    ) -> SystemsGraphResult {
        SystemsGraphResult(systems: systems, edges: edges, state: state, stateText: text, moreEdges: more, meta: LibraryFixtures.meta)
    }
}

@Suite("Systems map: layout")
struct MapLayoutTests {
    private func layout(_ keys: [String], _ pairs: [(String, String)]) -> MapLayout {
        MapLayoutEngine.layout(systems: MapFixtures.nodes(keys), edges: pairs.map { MapFixtures.edge($0.0, $0.1) })
    }

    @Test("the same answer draws the same picture, run after run, whatever order the daemon listed it in")
    func deterministic() {
        let pairs = [("a", "b"), ("a", "c"), ("b", "d"), ("c", "d"), ("e", "a")]
        let first = layout(["a", "b", "c", "d", "e", "z"], pairs)
        let second = layout(["a", "b", "c", "d", "e", "z"], pairs)
        let shuffled = MapLayoutEngine.layout(
            systems: MapFixtures.nodes(["z", "d", "b", "e", "c", "a"]), edges: pairs.reversed().map { MapFixtures.edge($0.0, $0.1) }
        )
        #expect(first.nodes.map(\.rect) == second.nodes.map(\.rect))
        #expect(first.edges.map(\.start) == second.edges.map(\.start))
        #expect(first.nodes.map(\.rect) == shuffled.nodes.map(\.rect), "systems are visited in key order, not the daemon's")
    }

    @Test("a system sits to the right of the one that points at it, and a loop does not hang and places both")
    func directionAndLoops() throws {
        let chain = layout(["a", "b", "c"], [("a", "b"), ("b", "c")])
        let (a, b, c) = (chain.nodes[0].rect, chain.nodes[1].rect, chain.nodes[2].rect)
        #expect(a.maxX < b.minX && b.maxX < c.minX, "sources sit beside, and left of, their first target")

        let loop = layout(["a", "b"], [("a", "b"), ("b", "a")])
        #expect(loop.nodes.count == 2 && loop.edges.count == 2)
        #expect(!loop.nodes[0].rect.intersects(loop.nodes[1].rect), "both systems are placed, not stacked")
        #expect(loop.nodes.allSatisfy { !$0.isAlone })

        let selfLoop = layout(["a"], [("a", "a")])
        #expect(selfLoop.edges.isEmpty && selfLoop.nodes.first?.isAlone == true, "a system pointing at itself is no connection")
    }

    @Test("more than twelve in a layer split into more columns; every one still gets its own place")
    func longColumn() {
        let targets = (0 ..< 15).map { "t\(String(format: "%02d", $0))" }
        let big = layout(["root"] + targets, targets.map { ("root", $0) })
        let targetNodes = big.nodes.filter { $0.key.hasPrefix("t") }
        #expect(Set(targetNodes.map(\.rect.minX)).count == 2, "12 and 3 in two columns")
        #expect(targetNodes.filter { $0.rect.minX == targetNodes[0].rect.minX }.count == 12)
        for (i, one) in big.nodes.enumerated() {
            for other in big.nodes[(i + 1)...] { #expect(!one.rect.intersects(other.rect)) }
        }
    }

    @Test("systems with no connection go in the quiet grid under the map, under their own heading")
    func isolated() throws {
        let map = layout(["a", "b", "x", "y", "z"], [("a", "b")])
        let alone = map.nodes.filter(\.isAlone)
        let connected = map.nodes.filter { !$0.isAlone }
        #expect(alone.map(\.key) == ["x", "y", "z"] && connected.map(\.key) == ["a", "b"])
        let lowest = try #require(connected.map(\.rect.maxY).max())
        #expect(alone.allSatisfy { $0.rect.minY > lowest })
        #expect(map.aloneHeading != nil)
        let noneAlone = layout(["a", "b"], [("a", "b")])
        #expect(noneAlone.aloneHeading == nil, "no heading when nothing is alone")
        let allQuiet = layout(["x", "y"], [])
        #expect(allQuiet.nodes.allSatisfy { $0.isAlone }, "no connections at all is all quiet")
    }

    @Test("repeated and unknown connections are dropped, not drawn twice or to nowhere")
    func edgeCleaning() {
        let map = layout(["a", "b"], [("a", "b"), ("a", "b"), ("a", "ghost"), ("ghost", "b")])
        #expect(map.edges.count == 1)
        #expect(map.nodes[0].outCount == 1 && map.nodes[1].inCount == 1)
    }

    @Test("every system says what it connects to in words, for VoiceOver and the caption")
    func words() {
        let map = layout(["a", "b", "c"], [("a", "b"), ("c", "b")])
        for node in map.nodes {
            #expect(!node.spoken.isEmpty && node.spoken.contains(node.title))
        }
        #expect(map.readingOrder.sorted() == Array(map.nodes.indices), "every system is reachable by the keyboard")
        #expect(map.edgesOfNode.count == 3 && map.edgesOfNode[1].count == 2)
    }

    @Test("arrow keys move to the system that lies that way, and nowhere past the edge")
    func neighbours() {
        let chain = layout(["a", "b", "c"], [("a", "b"), ("b", "c")])
        #expect(chain.neighbour(of: 0, .right) == 1 && chain.neighbour(of: 1, .right) == 2)
        #expect(chain.neighbour(of: 2, .left) == 1 && chain.neighbour(of: 1, .left) == 0)
        #expect(chain.neighbour(of: 0, .left) == nil && chain.neighbour(of: 2, .right) == nil)
        #expect(chain.neighbour(of: 0, .up) == nil)
        #expect(chain.neighbour(of: 99, .right) == nil, "an unknown system has no neighbour")
    }

    @Test("a line is hit near its curve and missed far from it")
    func hitTesting() throws {
        let map = layout(["a", "b"], [("a", "b")])
        let edge = try #require(map.edges.first)
        let onLine = edge.samples[edge.samples.count / 2]
        #expect(edge.distance(to: onLine) < 0.5)
        #expect(edge.distance(to: CGPoint(x: onLine.x, y: onLine.y + 300)) > 100)
        #expect(edge.box.contains(onLine))
    }

    @Test("a thousand lines and five hundred systems still finish (timing only warns)")
    func large() {
        let keys = (0 ..< 500).map { "s\(String(format: "%03d", $0))" }
        var pairs: [(String, String)] = []
        for i in 0 ..< 1000 { pairs.append((keys[i % 500], keys[(i * 7 + 3) % 500])) }
        let start = ContinuousClock.now
        let map = layout(keys, pairs)
        let took = ContinuousClock.now - start
        #expect(map.nodes.count == 500)
        #expect(map.edges.count <= 1000)
        if took > .seconds(2) { print("WARNING: map layout of 500 systems and 1000 lines took \(took); budget 2 s; machine is loaded") }
    }
}

@Suite("Systems map: zoom and shift")
struct MapViewportTests {
    private let size = CGSize(width: 800, height: 600)

    @Test("zooming keeps the map point under the pointer where it is")
    func anchor() {
        let start = MapViewport(zoom: 0.8, shift: CGSize(width: 40, height: -20))
        let anchor = CGPoint(x: 300, y: 200)
        let before = start.toMap(anchor)
        for factor in [MapViewport.step, 1 / MapViewport.step, 2.0] {
            let after = start.zoomed(by: factor, about: anchor)
            let now = after.toMap(anchor)
            #expect(abs(now.x - before.x) < 0.001 && abs(now.y - before.y) < 0.001)
        }
    }

    @Test("zoom stops at both ends, and a stopped zoom does not drift the picture")
    func clamp() {
        let anchor = CGPoint(x: 100, y: 100)
        let top = MapViewport().zoomed(by: 100, about: anchor)
        #expect(top.zoom == MapViewport.range.upperBound)
        #expect(top.zoomed(by: 2, about: anchor) == top)
        let bottom = MapViewport().zoomed(by: 0.0001, about: anchor)
        #expect(bottom.zoom == MapViewport.range.lowerBound)
        #expect(bottom.zoomed(by: 0.5, about: anchor) == bottom)
    }

    @Test("fit puts everything in view and centred, and never blows a small map up past 1.25")
    func fitting() {
        let bounds = CGRect(x: -500, y: -300, width: 3000, height: 1800)
        let fit = MapViewport.fitting(bounds, in: size)
        let centre = fit.toScreen(CGPoint(x: bounds.midX, y: bounds.midY))
        #expect(abs(centre.x - 400) < 0.001 && abs(centre.y - 300) < 0.001)
        let screen = CGRect(origin: fit.toScreen(bounds.origin), size: CGSize(width: bounds.width * fit.zoom, height: bounds.height * fit.zoom))
        #expect(CGRect(origin: .zero, size: size).contains(screen))
        #expect(MapViewport.fitting(CGRect(x: 0, y: 0, width: 100, height: 50), in: size).zoom == 1.25)
        #expect(MapViewport.fitting(.zero, in: size) == MapViewport(), "an empty map fits to nothing")
        #expect(MapViewport.fitting(bounds, in: .zero) == MapViewport())
    }

    @Test("revealing moves the least that brings a system into view, and nothing when it already is")
    func revealing() {
        let viewport = MapViewport()
        let inside = CGRect(x: 300, y: 200, width: 100, height: 50)
        #expect(viewport.revealing(inside, in: size) == viewport)
        let right = CGRect(x: 900, y: 200, width: 100, height: 50)
        let moved = viewport.revealing(right, in: size)
        let screen = moved.toScreen(right.origin)
        #expect(screen.x + right.width <= size.width - 40 + 0.001 && moved.shift.height == 0)
        let above = viewport.revealing(CGRect(x: 300, y: -200, width: 100, height: 50), in: size)
        #expect(above.toScreen(CGPoint(x: 300, y: -200)).y >= 40 - 0.001)
    }

    @Test("the visible part of the map follows zoom and shift")
    func visible() {
        let viewport = MapViewport(zoom: 2, shift: CGSize(width: -200, height: -100))
        let rect = viewport.visibleMapRect(in: size)
        #expect(rect == CGRect(x: 100, y: 50, width: 400, height: 300))
        #expect(viewport.visibleMapRect(in: size, margin: 20).width == 420)
    }
}

extension LibraryTestBackend: SystemsGraphProviding {
    private static let answers = Mutex<[ObjectIdentifier: Result<SystemsGraphResult, ShellError>]>([:])

    func setGraph(_ result: Result<SystemsGraphResult, ShellError>) {
        Self.answers.withLock { $0[ObjectIdentifier(self)] = result }
    }

    func systemsGraph(_: SystemsGraphParams) async throws -> SystemsGraphResult {
        guard let answer = Self.answers.withLock({ $0[ObjectIdentifier(self)] }) else { throw ShellError.connectionLost }
        return try answer.get()
    }
}

/// Waits (bounded; a busy machine makes timers late) until `condition` holds.
@MainActor
private func until(_ seconds: Double = 20, _ condition: () -> Bool) async -> Bool {
    let end = ContinuousClock.now + .seconds(seconds)
    while ContinuousClock.now < end {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(25))
    }
    return condition()
}

@Suite("Systems map: model")
@MainActor
struct SystemsMapModelTests {
    private let scope = Scope(repoID: "r_map", kind: .default)

    private func model(_ answer: Result<SystemsGraphResult, ShellError>) -> SystemsMapModel {
        let backend = LibraryTestBackend()
        backend.setGraph(answer)
        return SystemsMapModel(scope: scope, backend: backend)
    }

    private func ready(_ keys: [String] = ["a", "b", "c"], _ pairs: [(String, String)] = [("a", "b"), ("b", "c")]) -> Result<SystemsGraphResult, ShellError> {
        .success(MapFixtures.result(systems: MapFixtures.nodes(keys), edges: pairs.map { MapFixtures.edge($0.0, $0.1) }, more: 4))
    }

    @Test("a ready answer is a picture, with how many weaker lines were left out")
    func readyState() async throws {
        let map = model(ready())
        await map.load()
        guard case let .ready(done) = map.phase else { Issue.record("expected a picture, got \(map.phase)"); return }
        #expect(done.layout.nodes.count == 3 && done.moreEdges == 4)
        #expect(map.layout?.edges.count == 2)
    }

    @Test("connections not worked out yet, and none found, each say their own sentence")
    func quietStates() async {
        let notYet = model(.success(MapFixtures.result(systems: MapFixtures.nodes(["a"]), edges: [], state: "not_computed", text: "Plumb is still working out how systems connect.")))
        await notYet.load()
        guard case let .notComputed(text) = notYet.phase else { Issue.record("expected not computed, got \(notYet.phase)"); return }
        #expect(text == "Plumb is still working out how systems connect.")
        #expect(notYet.layout == nil)

        let none = model(.success(MapFixtures.result(systems: MapFixtures.nodes(["a", "b"]), edges: [], state: "no_connections", text: "No system refers to another.")))
        await none.load()
        guard case let .noConnections(text) = none.phase else { Issue.record("expected no connections, got \(none.phase)"); return }
        #expect(text == "No system refers to another.")
    }

    @Test("a failed answer shows the failure, and loading again recovers")
    func failure() async {
        let backend = LibraryTestBackend()
        backend.setGraph(.failure(.connectionLost))
        let map = SystemsMapModel(scope: scope, backend: backend)
        await map.load()
        guard case let .failed(error) = map.phase else { Issue.record("expected failed, got \(map.phase)"); return }
        #expect(error == .connectionLost)
        backend.setGraph(ready())
        await map.load()
        #expect(map.layout != nil)
    }

    @Test("a backend that cannot draw the map (fixtures) says it cannot reach Plumb instead of inventing a picture")
    func notAProvider() async throws {
        let map = SystemsMapModel(scope: scope, backend: try FixtureShellBackend(fixtures: DemoFixtures.locate(), scripts: [:]))
        await map.load()
        guard case .failed = map.phase else { Issue.record("expected the offline state, got \(map.phase)"); return }
        #expect(map.layout == nil)
    }

    @Test("what was picked is cleared when the systems change and kept when they do not")
    func selection() async {
        let backend = LibraryTestBackend()
        backend.setGraph(ready())
        let map = SystemsMapModel(scope: scope, backend: backend)
        await map.load()
        map.selection = .system(1)
        await map.load()
        #expect(map.selection == .system(1), "the same systems keep the pick")
        backend.setGraph(ready(["a", "b", "c", "d"], [("a", "b"), ("b", "c"), ("c", "d")]))
        await map.load()
        #expect(map.selection == nil && map.focus == nil)
    }

    @Test("a picked thing wins over a hovered one; a system under the pointer only lights up, a line opens its panel")
    func focusRules() async {
        let map = model(ready())
        await map.load()
        map.pointerOver(.system(0))
        #expect(map.focus == .system(0) && map.panelFocus == nil)
        map.pointerOver(.connection(1))
        #expect(map.panelFocus == .connection(1))
        map.selection = .system(2)
        #expect(map.focus == .system(2) && map.panelFocus == .system(2))
    }

    @Test("Esc closes what is picked first, then what is hovered")
    func dismissOrder() async {
        let map = model(ready())
        await map.load()
        map.selection = .system(0)
        map.pointerOver(.connection(0))
        map.dismiss()
        #expect(map.selection == nil && map.focus == .connection(0))
        map.dismiss()
        #expect(map.focus == nil)
    }

    @Test("leaving a line keeps its panel for a moment so the pointer can reach it, and the panel itself holds it open")
    func hoverGrace() async throws {
        let map = model(ready())
        await map.load()
        map.pointerOver(.connection(0))
        map.pointerOver(nil)
        #expect(map.panelFocus == .connection(0), "still there straight after leaving")
        #expect(await until { map.panelFocus == nil }, "gone once the grace is over")

        map.pointerOver(.connection(1))
        map.panelHover(true)
        map.pointerOver(nil)
        try await Task.sleep(for: .milliseconds(1000))
        #expect(map.panelFocus == .connection(1), "the pointer is on the panel, so it stays")
        map.panelHover(false)
        #expect(await until { map.panelFocus == nil })
    }
}
