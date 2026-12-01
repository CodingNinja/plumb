import Foundation
import PlumbClient

/// One call's share of a job's evidence. `positions` are indices into the job's `input.evidence`: the model cites
/// them, so they never change when evidence is split.
public struct EvidenceChunk: Hashable, Sendable {
    public var positions: [Int]
    /// "Part 2 of 3", for the chunk header; nil when the job fits in one call.
    public var part: Int?
    public var parts: Int?
}

/// Packs a job's evidence into calls that fit the input budget (APP_DESIGN §11.2, chunker).
///
/// plumbd already splits documents into sentences (fenced code, tables and front matter never reach the worker as
/// separate sentences), so chunking here works on whole evidence items: deterministic, in document order, never
/// splitting an item. An item longer than the whole budget is cut at a word boundary (the cut text is still a prefix
/// of the source, so citations and quotes stay true). Grouped evidence (old/new, a/b, candidates) is split so that
/// every chunk keeps the same share of each group.
public enum EvidenceChunker {
    /// Chunks for a task that runs map-reduce (doc.summarize, change.explain): as few chunks as fit the budget.
    public static func chunks(_ evidence: [AIEvidence], budget: Int, cost: (AIEvidence) -> Int = defaultCost) -> [EvidenceChunk] {
        guard !evidence.isEmpty else { return [] }
        let groups = grouped(evidence)
        let total = evidence.reduce(0) { $0 + cost($1) }
        var count = max(1, Int((Double(total) / Double(max(1, budget))).rounded(.up)))
        // Grow the count until every chunk fits (a long item can push one chunk over).
        while count < evidence.count {
            let split = split(groups, into: count)
            if split.allSatisfy({ chunk in chunk.reduce(0) { $0 + cost(evidence[$1]) } <= budget }) {
                return label(split)
            }
            count += 1
        }
        return label(split(groups, into: min(count, evidence.count)))
    }

    /// Halves a chunk (the context-overflow retry, §11.2: split in half, at most 3 levels), keeping group shares.
    public static func halve(_ chunk: EvidenceChunk, evidence: [AIEvidence]) -> [EvidenceChunk] {
        guard chunk.positions.count > 1 else { return [chunk] }
        let sub = grouped(chunk.positions.map { evidence[$0] }, positions: chunk.positions)
        return split(sub, into: 2).filter { !$0.isEmpty }.map { EvidenceChunk(positions: $0) }
    }

    /// For a task that answers from all of its evidence at once (answer.cite, the adjudications, fix prompts): the
    /// longest prefix of every group that fits, in order. What is left out is never cited.
    public static func fit(_ evidence: [AIEvidence], budget: Int, cost: (AIEvidence) -> Int = defaultCost) -> EvidenceChunk {
        let groups = grouped(evidence)
        var taken = Array(repeating: 0, count: groups.count)
        var used = 0
        var progressed = true
        // Round-robin over the groups so each keeps its opening items.
        while progressed {
            progressed = false
            for g in groups.indices where taken[g] < groups[g].count {
                let p = groups[g][taken[g]]
                let c = cost(evidence[p])
                if used + c > budget { continue }
                used += c
                taken[g] += 1
                progressed = true
            }
        }
        let positions = groups.indices.flatMap { groups[$0].prefix(taken[$0]) }.sorted()
        return EvidenceChunk(positions: positions)
    }

    /// The default cost of one item: its text plus the wrapper the prompt puts round it.
    public static func defaultCost(_ e: AIEvidence) -> Int {
        TokenBudget.estimate(e.text) + 12
    }

    // MARK: Helpers

    /// Positions grouped by role, groups in first-seen order.
    private static func grouped(_ evidence: [AIEvidence], positions: [Int]? = nil) -> [[Int]] {
        var order: [String] = []
        var groups: [String: [Int]] = [:]
        for (i, e) in evidence.enumerated() {
            let role = e.role ?? ""
            if groups[role] == nil { order.append(role) }
            groups[role, default: []].append(positions?[i] ?? i)
        }
        return order.map { groups[$0]! }
    }

    /// Splits each group into `count` consecutive runs of near-equal length and zips run i of every group.
    private static func split(_ groups: [[Int]], into count: Int) -> [[Int]] {
        var out = Array(repeating: [Int](), count: count)
        for group in groups {
            let n = group.count
            for k in 0..<count {
                let lo = n * k / count
                let hi = n * (k + 1) / count
                out[k].append(contentsOf: group[lo..<hi])
            }
        }
        return out.map { $0.sorted() }.filter { !$0.isEmpty }
    }

    private static func label(_ runs: [[Int]]) -> [EvidenceChunk] {
        guard runs.count > 1 else { return runs.map { EvidenceChunk(positions: $0) } }
        return runs.enumerated().map { EvidenceChunk(positions: $1, part: $0 + 1, parts: runs.count) }
    }
}
