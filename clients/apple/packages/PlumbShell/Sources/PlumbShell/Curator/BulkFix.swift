import Foundation
import PlumbClient

// "Fix Everything" (design/ideas.ai-curator.md section 2): one action accepts every suggestion that has evidence and
// is not "not sure", after a sheet says what will change. The corrections are one bulk step, so one Undo reverses them
// all and their entries are recorded as bulk accepts (ac-09 counts those apart). Document rewrites are never written:
// they are proposed together as one set the person reviews as one batch.

public struct CuratorRewriteParams: Codable, Hashable, Sendable {
    public var repoID: String
    public var meta: WriteMeta?
    public init(repoID: String, meta: WriteMeta? = nil) {
        self.repoID = repoID
        self.meta = meta
    }

    enum CodingKeys: String, CodingKey {
        case repoID = "repo_id"
        case meta = "_meta"
    }
}

/// What Fix Everything needs about document rewrites (ac-10). A backend without it still gets the corrections; the
/// sheet just doesn't mention rewrites.
public protocol CuratorRewriteBackend: Sendable {
    /// How many rewrites would be proposed.
    func curatorRewritesPending(_ params: CuratorRewriteParams) async throws -> Int
    /// Proposes them as one set (nothing is written to a document) and says how many.
    func curatorProposeRewrites(_ params: CuratorRewriteParams) async throws -> Int
}

/// Fix Everything's sheet in numbers, all known before anything changes.
struct FixEverythingPlan: Equatable {
    var accepting: [String]
    var notSure: Int
    var removing: Int
    var rewrites: Int
    /// There is something to do: a correction or a rewrite to propose.
    var isEmpty: Bool { accepting.isEmpty && rewrites == 0 }
}

extension CuratorModel {
    /// What Fix Everything would do now, over everything still to check.
    var fixEverythingPlan: FixEverythingPlan {
        FixEverythingPlan(
            accepting: pending.filter(\.acceptableInBulk).map(\.id),
            notSure: pending.count { !$0.hasAnswer },
            removing: pending.count { $0.hasAnswer && $0.removes },
            rewrites: rewritesPending
        )
    }

    var canFixEverything: Bool { !working && phase == .ready && !fixEverythingPlan.isEmpty }

    /// Reads how many rewrites are waiting, for the sheet. Changes nothing.
    func refreshRewrites() async {
        guard let rewrites = backend as? any CuratorRewriteBackend else { rewritesPending = 0; return }
        rewritesPending = max(0, (try? await rewrites.curatorRewritesPending(CuratorRewriteParams(repoID: repoID))) ?? 0)
    }

    /// Accepts every suggestion in the plan as ONE bulk step (one Undo), then proposes the rewrites as one set.
    func fixEverything() async {
        guard canFixEverything else { return }
        let plan = fixEverythingPlan
        if !plan.accepting.isEmpty {
            await send(plan.accepting.map { CuratorDecision(suggestionID: $0, action: .accept) }, bulk: true, outcome: .accepted)
            guard actionError == nil else { return }
            undoManager?.setActionName(CuratorText.fixUndoName(plan.accepting.count))
        }
        guard plan.rewrites > 0, let rewrites = backend as? any CuratorRewriteBackend else { return }
        do {
            proposedRewrites = try await rewrites.curatorProposeRewrites(CuratorRewriteParams(repoID: repoID, meta: metas.newWrite(repoID: repoID)))
            rewritesPending = 0
        } catch let error as ShellError {
            actionError = error
        } catch {
            actionError = ShellError(client: error)
        }
    }
}

extension CuratorText {
    static var fixButton: String { string("curator.fix.button") }
    static var fixHelp: String { string("curator.fix.help") }
    static var fixNoneHelp: String { string("curator.fix.none.help") }
    static func fixQuestion(_ n: Int) -> String { string("curator.fix.question \(n)") }
    static func fixUndoName(_ n: Int) -> String { string("curator.undo.fix \(n)") }
    static var fixConfirm: String { string("curator.fix.confirm") }
    static func fixProposed(_ n: Int) -> String { string("curator.fix.proposed \(n)") }

    /// The sheet's message: how many will be corrected, how many stay not sure, how many rewrites are proposed.
    static func fixMessage(_ plan: FixEverythingPlan) -> String {
        var parts = [string("curator.fix.corrected \(plan.accepting.count)")]
        if plan.notSure > 0 { parts.append(string("curator.fix.notSure \(plan.notSure)")) }
        if plan.removing > 0 { parts.append(string("curator.fix.removing \(plan.removing)")) }
        if plan.rewrites > 0 { parts.append(string("curator.fix.rewrites \(plan.rewrites)")) }
        parts.append(string("curator.fix.undo"))
        return parts.joined(separator: " ")
    }
}
