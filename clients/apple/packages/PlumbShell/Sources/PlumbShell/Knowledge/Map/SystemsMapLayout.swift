import CoreGraphics
import Foundation
import PlumbClient

/// One system on the map: where it sits, and every word it shows or says, worked out once with the layout.
struct MapNode: Sendable, Identifiable {
    let id: Int
    let key: String
    let title: String
    /// Where it sits, in map units (not screen points).
    let rect: CGRect
    let outCount: Int
    let inCount: Int
    /// The small line under the title: "3 connections".
    let caption: String
    /// What VoiceOver says: its name and what it connects to, in words.
    let spoken: String
    /// True when no other system is connected to it (it sits in the quiet group under the map).
    let isAlone: Bool
}

/// One connection: a curve from one system to another, with the words and evidence behind it.
struct MapEdge: Sendable, Identifiable {
    let id: Int
    let from: Int
    let to: Int
    /// "Billing's documents refer to Accounts" (the backend's own words).
    let label: String
    let count: Int
    /// 0...1 against the strongest connection; sets the line weight.
    let strength: Double
    let evidence: [SystemGraphEvidence]
    /// True when the code shows the connection (code uses code); false when documents do.
    var isCode = false
    let start: CGPoint
    let control1: CGPoint
    let control2: CGPoint
    let end: CGPoint
    /// Points along the curve, for finding the line under the pointer without any per-frame geometry work.
    let samples: [CGPoint]
    /// The rectangle that holds the curve and its control points (map units), for skipping lines out of view.
    let box: CGRect

    /// The pointer's distance to the line, in map units.
    func distance(to point: CGPoint) -> CGFloat {
        var best = CGFloat.greatestFiniteMagnitude
        for index in 1 ..< samples.count {
            best = min(best, Self.distance(point, from: samples[index - 1], to: samples[index]))
        }
        return best
    }

    private static func distance(_ p: CGPoint, from a: CGPoint, to b: CGPoint) -> CGFloat {
        let dx = b.x - a.x, dy = b.y - a.y
        let lengthSquared = dx * dx + dy * dy
        guard lengthSquared > 0 else { return hypot(p.x - a.x, p.y - a.y) }
        let t = max(0, min(1, ((p.x - a.x) * dx + (p.y - a.y) * dy) / lengthSquared))
        return hypot(p.x - (a.x + t * dx), p.y - (a.y + t * dy))
    }
}

enum MapDirection: Sendable { case left, right, up, down }

/// The whole picture, computed once from one `systems.graph` answer: the same answer always gives the same picture.
struct MapLayout: Sendable {
    var nodes: [MapNode]
    var edges: [MapEdge]
    /// The smallest rectangle that holds every system (map units).
    var bounds: CGRect
    /// Where the heading of the group of systems with no connections goes; nil when there is no such group.
    var aloneHeading: CGRect?
    /// Tab order: connected systems left to right, then the ones with no connections.
    var readingOrder: [Int]
    /// For each system, the connections that start or end at it, strongest first.
    var edgesOfNode: [[Int]]

    static let empty = MapLayout(nodes: [], edges: [], bounds: .zero, aloneHeading: nil, readingOrder: [], edgesOfNode: [])

    /// The system next to `index` in a direction, by where they sit; nil when nothing lies that way.
    func neighbour(of index: Int, _ direction: MapDirection) -> Int? {
        guard nodes.indices.contains(index) else { return nil }
        let origin = CGPoint(x: nodes[index].rect.midX, y: nodes[index].rect.midY)
        var best: (id: Int, score: CGFloat)?
        for node in nodes where node.id != index {
            let dx = node.rect.midX - origin.x, dy = node.rect.midY - origin.y
            let (along, across): (CGFloat, CGFloat) = switch direction {
            case .right: (dx, abs(dy))
            case .left: (-dx, abs(dy))
            case .down: (dy, abs(dx))
            case .up: (-dy, abs(dx))
            }
            guard along > 1, across <= along * 2.5 + MapLayoutEngine.nodeSize.height else { continue }
            let score = along + across * 2
            if best == nil || score < best!.score { best = (node.id, score) }
        }
        return best?.id
    }
}

/// Places the systems. Layered, left to right: a system that others point at sits to the right of the ones pointing at
/// it, and systems in a column are ordered to keep the lines short. Systems with no connections sit in a quiet grid
/// under the rest. No randomness and no clock: nodes are visited in key order, ties break on position in that order.
enum MapLayoutEngine {
    static let nodeSize = CGSize(width: 184, height: 56)
    private static let gapBetweenColumns: CGFloat = 104
    private static let gapWithinColumn: CGFloat = 36
    private static let gapBetweenRows: CGFloat = 20
    private static let namesPerColumn = 12
    private static let sweeps = 4
    private static let curveSamples = 24

    static func layout(systems: [SystemGraphNode], edges: [SystemGraphEdge]) -> MapLayout {
        let sorted = systems.sorted { $0.key < $1.key }
        var index: [String: Int] = [:]
        for (i, system) in sorted.enumerated() where index[system.key] == nil { index[system.key] = i }
        let count = sorted.count
        guard count > 0 else { return .empty }

        // Edges that name two different, known systems; each pair once (the strongest, which comes first).
        var seen = Set<Int>()
        var valid: [(from: Int, to: Int, edge: SystemGraphEdge)] = []
        for edge in edges {
            guard let a = index[edge.from], let b = index[edge.to], a != b, seen.insert(a * count + b).inserted else { continue }
            valid.append((a, b, edge))
        }

        var succ = [[Int]](repeating: [], count: count)
        var pred = [[Int]](repeating: [], count: count)
        for edge in valid {
            succ[edge.from].append(edge.to)
            pred[edge.to].append(edge.from)
        }
        for i in 0 ..< count {
            succ[i].sort()
            pred[i].sort()
        }
        let connected = (0 ..< count).filter { !succ[$0].isEmpty || !pred[$0].isEmpty }
        let alone = (0 ..< count).filter { succ[$0].isEmpty && pred[$0].isEmpty }
            .sorted { (sorted[$0].title, sorted[$0].key) < (sorted[$1].title, sorted[$1].key) }

        let layer = layers(count: count, connected: connected, succ: succ, pred: pred)
        let columns = order(layers: layer, connected: connected, succ: succ, pred: pred)

        // Positions.
        var rects = [CGRect](repeating: .zero, count: count)
        var x: CGFloat = 0
        var minY = CGFloat.greatestFiniteMagnitude, maxY = -CGFloat.greatestFiniteMagnitude
        var reading: [Int] = []
        for layerNodes in columns {
            let chunks = stride(from: 0, to: layerNodes.count, by: namesPerColumn).map {
                Array(layerNodes[$0 ..< min($0 + namesPerColumn, layerNodes.count)])
            }
            for (chunkIndex, chunk) in chunks.enumerated() {
                let height = CGFloat(chunk.count) * (nodeSize.height + gapBetweenRows) - gapBetweenRows
                var y = -height / 2
                for node in chunk {
                    rects[node] = CGRect(origin: CGPoint(x: x, y: y), size: nodeSize)
                    minY = min(minY, y)
                    maxY = max(maxY, y + nodeSize.height)
                    y += nodeSize.height + gapBetweenRows
                    reading.append(node)
                }
                x += nodeSize.width + (chunkIndex == chunks.count - 1 ? gapBetweenColumns : gapWithinColumn)
            }
        }
        let connectedWidth = connected.isEmpty ? 0 : x - gapBetweenColumns
        var heading: CGRect?
        if !alone.isEmpty {
            let perRow = connected.isEmpty
                ? 5
                : max(2, min(8, Int((connectedWidth + gapBetweenRows) / (nodeSize.width + gapBetweenRows))))
            var top: CGFloat = 0
            if !connected.isEmpty {
                heading = CGRect(x: 0, y: maxY + 64, width: max(connectedWidth, nodeSize.width * 2), height: 24)
                top = maxY + 104
            }
            for (slot, node) in alone.enumerated() {
                let row = slot / perRow, column = slot % perRow
                rects[node] = CGRect(
                    x: CGFloat(column) * (nodeSize.width + gapBetweenRows),
                    y: top + CGFloat(row) * (nodeSize.height + gapBetweenRows),
                    width: nodeSize.width, height: nodeSize.height
                )
                reading.append(node)
            }
        }

        let nodes = makeNodes(sorted: sorted, rects: rects, valid: valid, alone: Set(alone))
        let mapEdges = makeEdges(valid: valid, rects: rects)
        var edgesOfNode = [[Int]](repeating: [], count: count)
        for edge in mapEdges {
            edgesOfNode[edge.from].append(edge.id)
            edgesOfNode[edge.to].append(edge.id)
        }
        var bounds = rects.reduce(CGRect.null) { $0.union($1) }
        if let heading { bounds = bounds.union(heading) }
        return MapLayout(
            nodes: nodes, edges: mapEdges, bounds: bounds, aloneHeading: heading, readingOrder: reading, edgesOfNode: edgesOfNode
        )
    }

    // MARK: Layers

    /// Which column each connected system sits in. A loop is broken at the line that closes it (found by walking from
    /// the systems nothing points at), the rest is columns by longest path, and a system nothing points at is pulled
    /// up beside the first thing it points at so its lines stay short.
    private static func layers(count: Int, connected: [Int], succ: [[Int]], pred: [[Int]]) -> [Int] {
        var state = [UInt8](repeating: 0, count: count)
        var dagSucc = [[Int]](repeating: [], count: count)
        let roots = connected.sorted { (pred[$0].count, $0) < (pred[$1].count, $1) }
        for root in roots where state[root] == 0 {
            var stack: [(node: Int, next: Int)] = [(root, 0)]
            state[root] = 1
            while let top = stack.last {
                if top.next < succ[top.node].count {
                    stack[stack.count - 1].next += 1
                    let child = succ[top.node][top.next]
                    switch state[child] {
                    case 1: break // closes a loop: left out of the layering
                    case 2: dagSucc[top.node].append(child)
                    default:
                        dagSucc[top.node].append(child)
                        state[child] = 1
                        stack.append((child, 0))
                    }
                } else {
                    state[top.node] = 2
                    stack.removeLast()
                }
            }
        }
        var dagPredCount = [Int](repeating: 0, count: count)
        for node in connected { for child in dagSucc[node] { dagPredCount[child] += 1 } }
        var layer = [Int](repeating: 0, count: count)
        var ready = connected.filter { dagPredCount[$0] == 0 }
        var head = 0
        while head < ready.count {
            let node = ready[head]
            head += 1
            for child in dagSucc[node] {
                layer[child] = max(layer[child], layer[node] + 1)
                dagPredCount[child] -= 1
                if dagPredCount[child] == 0 { ready.append(child) }
            }
        }
        var hasPred = [Bool](repeating: false, count: count)
        for node in connected { for child in dagSucc[node] { hasPred[child] = true } }
        for node in connected where !hasPred[node] && !dagSucc[node].isEmpty {
            layer[node] = max(0, (dagSucc[node].map { layer[$0] }.min() ?? 1) - 1)
        }
        return layer
    }

    /// The order inside each column: a few sweeps that put a system near the average place of its neighbours.
    private static func order(layers layer: [Int], connected: [Int], succ: [[Int]], pred: [[Int]]) -> [[Int]] {
        guard let deepest = connected.map({ layer[$0] }).max() else { return [] }
        var columns = [[Int]](repeating: [], count: deepest + 1)
        for node in connected { columns[layer[node]].append(node) }
        var place = [Double](repeating: 0, count: layer.count)
        func refresh() {
            for column in columns where !column.isEmpty {
                for (rank, node) in column.enumerated() { place[node] = (Double(rank) + 0.5) / Double(column.count) }
            }
        }
        func sweep(_ column: Int, towards lower: Bool) {
            let keyed: [(node: Int, value: Double)] = columns[column].map { node in
                let neighbours = (succ[node] + pred[node]).filter { lower ? layer[$0] < column : layer[$0] > column }
                guard !neighbours.isEmpty else { return (node, place[node]) }
                return (node, neighbours.reduce(0) { $0 + place[$1] } / Double(neighbours.count))
            }
            columns[column] = keyed.sorted { ($0.value, $0.node) < ($1.value, $1.node) }.map(\.node)
            for (rank, node) in columns[column].enumerated() { place[node] = (Double(rank) + 0.5) / Double(columns[column].count) }
        }
        refresh()
        for _ in 0 ..< sweeps {
            if deepest > 0 {
                for column in 1 ... deepest { sweep(column, towards: true) }
                for column in stride(from: deepest - 1, through: 0, by: -1) { sweep(column, towards: false) }
            }
        }
        return columns
    }

    // MARK: Words and curves

    private static func makeNodes(
        sorted: [SystemGraphNode], rects: [CGRect], valid: [(from: Int, to: Int, edge: SystemGraphEdge)], alone: Set<Int>
    ) -> [MapNode] {
        var outgoing = [[Int]](repeating: [], count: sorted.count)
        var incoming = [[Int]](repeating: [], count: sorted.count)
        for edge in valid {
            outgoing[edge.from].append(edge.to)
            incoming[edge.to].append(edge.from)
        }
        return sorted.indices.map { i in
            let total = outgoing[i].count + incoming[i].count
            let caption = total == 0
                ? SystemsMapText.string("systems.map.node.connections.none")
                : SystemsMapText.string("systems.map.node.connections \(total)")
            var sentences = [sorted[i].title + "."]
            if total == 0 {
                sentences.append(SystemsMapText.string(PageNames.currentRegister == .plain ? "systems.plain.map.node.alone" : "systems.map.node.alone"))
            } else {
                if !outgoing[i].isEmpty {
                    sentences.append(SystemsMapText.string("systems.map.node.refersTo \(names(outgoing[i], in: sorted))"))
                }
                if !incoming[i].isEmpty {
                    sentences.append(SystemsMapText.string("systems.map.node.referredBy \(names(incoming[i], in: sorted))"))
                }
            }
            return MapNode(
                id: i, key: sorted[i].key, title: sorted[i].title, rect: rects[i], outCount: outgoing[i].count,
                inCount: incoming[i].count, caption: caption, spoken: sentences.joined(separator: " "), isAlone: alone.contains(i)
            )
        }
    }

    /// "Accounts, Docs and Search", or the first five and "3 more".
    private static func names(_ others: [Int], in systems: [SystemGraphNode]) -> String {
        let titles = others.map { systems[$0].title }
        let shown = Array(titles.prefix(5))
        let extra = titles.count - shown.count
        let all = extra > 0 ? shown + [SystemsMapText.string("systems.map.list.more \(extra)")] : shown
        return ListFormatter.localizedString(byJoining: all)
    }

    private static func makeEdges(valid: [(from: Int, to: Int, edge: SystemGraphEdge)], rects: [CGRect]) -> [MapEdge] {
        let pairs = Set(valid.map { $0.from * rects.count + $0.to })
        return valid.enumerated().map { id, item in
            let a = rects[item.from], b = rects[item.to]
            let hasReverse = pairs.contains(item.to * rects.count + item.from)
            let bend: CGFloat = hasReverse ? (item.from < item.to ? 16 : -16) : 0
            let start: CGPoint, end: CGPoint, c1: CGPoint, c2: CGPoint
            if b.minX >= a.maxX {
                start = CGPoint(x: a.maxX, y: a.midY)
                end = CGPoint(x: b.minX, y: b.midY)
                let pull = max(40, (end.x - start.x) * 0.5)
                c1 = CGPoint(x: start.x + pull, y: start.y + bend)
                c2 = CGPoint(x: end.x - pull, y: end.y + bend)
            } else if b.maxX <= a.minX {
                start = CGPoint(x: a.minX, y: a.midY)
                end = CGPoint(x: b.maxX, y: b.midY)
                let pull = max(40, (start.x - end.x) * 0.5)
                c1 = CGPoint(x: start.x - pull, y: start.y + bend)
                c2 = CGPoint(x: end.x + pull, y: end.y + bend)
            } else {
                // Same column: leave from the side facing the other system, bulging out past the column's edge.
                let down = b.midY > a.midY
                start = CGPoint(x: a.midX, y: down ? a.maxY : a.minY)
                end = CGPoint(x: b.midX, y: down ? b.minY : b.maxY)
                c1 = CGPoint(x: start.x + 90 + bend, y: start.y)
                c2 = CGPoint(x: end.x + 90 + bend, y: end.y)
            }
            var samples: [CGPoint] = []
            samples.reserveCapacity(curveSamples + 1)
            for step in 0 ... curveSamples {
                let t = CGFloat(step) / CGFloat(curveSamples), u = 1 - t
                let w0 = u * u * u, w1 = 3 * u * u * t, w2 = 3 * u * t * t, w3 = t * t * t
                samples.append(CGPoint(
                    x: w0 * start.x + w1 * c1.x + w2 * c2.x + w3 * end.x,
                    y: w0 * start.y + w1 * c1.y + w2 * c2.y + w3 * end.y
                ))
            }
            return MapEdge(
                id: id, from: item.from, to: item.to, label: item.edge.label, count: Int(item.edge.count),
                strength: min(1, max(0, item.edge.strength)), evidence: Array(item.edge.evidence.prefix(5)), isCode: item.edge.kind == "code",
                start: start, control1: c1, control2: c2, end: end, samples: samples,
                box: CGRect(
                    x: min(start.x, c1.x, c2.x, end.x), y: min(start.y, c1.y, c2.y, end.y),
                    width: max(start.x, c1.x, c2.x, end.x) - min(start.x, c1.x, c2.x, end.x),
                    height: max(start.y, c1.y, c2.y, end.y) - min(start.y, c1.y, c2.y, end.y)
                ).insetBy(dx: -4, dy: -4)
            )
        }
    }
}
