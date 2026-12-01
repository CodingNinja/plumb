import PlumbClient
import PlumbDesign
import SwiftUI

/// Reads one decision for a page that opens it one level deeper (a decision on a System page, the decision an idea
/// grew into). The host of the page gives it; without one (previews, renders) those links keep going to the Decisions page.
private struct NestedDecisionModelKey: EnvironmentKey {
    static let defaultValue: KnowledgeDetailModel<DecisionsGetResult>? = nil
}

extension EnvironmentValues {
    var nestedDecisionModel: KnowledgeDetailModel<DecisionsGetResult>? {
        get { self[NestedDecisionModelKey.self] }
        set { self[NestedDecisionModelKey.self] = newValue }
    }
}

extension DrillPlace {
    /// Opens a decision one level deeper when this page is drilled in and the host can read it; false when the caller
    /// should go to the Decisions page instead.
    @MainActor func openDecisionDeeper(_ key: String, reading model: KnowledgeDetailModel<DecisionsGetResult>?) -> Bool {
        guard item != nil, model != nil, !key.isEmpty else { return false }
        enterNested(DrillItemRef(kind: .decisions, key: key))
        return true
    }
}

/// A decision opened from another page's drill (Systems › Engine Trim › the decision): the right column shows the
/// decision's page. It reads the decision by key, so no list is needed, and tells the window its title for the
/// breadcrumb. Back (⌘[, Esc, ⌘↑ or the breadcrumb) returns to the page it came from.
struct NestedDecisionPage: View {
    let ref: DrillItemRef
    let actions: KnowledgeActions

    @Environment(\.nestedDecisionModel) private var model
    @Environment(\.drillPlace) private var place
    @State private var row: DecisionRow?
    @State private var failure: ShellError?
    @State private var attempt = 0

    private struct Request: Hashable {
        let key: String
        let attempt: Int
    }

    var body: some View {
        Group {
            if let model {
                content(model)
                    .task(id: Request(key: ref.key, attempt: attempt)) { await read(model) }
            } else {
                StateView.loading()
            }
        }
        .accessibilityElement(children: .contain)
    }

    /// The page's header shows as soon as the decision is read; the page then reads its own sections (as in the list).
    @ViewBuilder private func content(_ model: KnowledgeDetailModel<DecisionsGetResult>) -> some View {
        if let row, row.key == ref.key {
            DecisionPage(
                row: row, model: model, reloads: attempt, actions: actions,
                select: { next in place?.enterNested(DrillItemRef(kind: .decisions, key: next)) }
            )
        } else if let failure {
            StateView.failure(failure) { attempt += 1 }
        } else {
            StateView.loading()
        }
    }

    private func read(_ model: KnowledgeDetailModel<DecisionsGetResult>) async {
        failure = nil
        do {
            let result = try await model.read(ref.key)
            row = result.decision
            place?.describeNested(ref, result.decision.title)
        } catch is CancellationError {
            return
        } catch {
            failure = ShellError(client: error)
        }
    }
}
