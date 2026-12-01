import Foundation
import PlumbClient
@testable import PlumbRender

/// A proposal with every dependency kind, a structural optional one and the working-tree warning, for rendering.
enum SheetFixtures {
    static let commit = "a83f21d9c0e4b7561234567890abcdef12345678"

    static func dependencies() -> [VerifyDependency] {
        [
            VerifyDependency(
                dependencyID: "dep_file", kind: .file, label: "src/trim/trim_controller.cpp", path: "src/trim/trim_controller.cpp",
                hash: "7f82a1c0de", tier: .direct, defaultChecked: true, optional: false
            ),
            VerifyDependency(
                dependencyID: "dep_symbol", kind: .symbol, label: "TrimController::tick()", symbol: "TrimController::tick()",
                signatureHash: "2a90bb11", bodyHash: "91de44f0", tier: .direct, defaultChecked: true, optional: false
            ),
            VerifyDependency(
                dependencyID: "dep_literal", kind: .literal, label: "\"0x1F201\" in src/trim/trim_broadcast.cpp",
                literal: "0x1F201", tier: .direct, defaultChecked: true, optional: false
            ),
            VerifyDependency(
                dependencyID: "dep_structural", kind: .file, label: "src/helm/helm_trim_view.swift", path: "src/helm/helm_trim_view.swift",
                hash: "c03f9a12", tier: .structural, defaultChecked: false, optional: true
            ),
        ]
    }

    static func draft(withWarning: Bool) -> VerifyDraft {
        let warnings = withWarning ? [VerifyWarning(
            kind: .uncommittedChanges, messageKey: "verify.warning.uncommitted",
            text: "Working tree has 2 uncommitted changes in locked files — verifying against HEAD.",
            paths: ["src/trim/trim_controller.cpp", "src/trim/trim_broadcast.cpp"]
        )] : []
        return VerifyDraft(VerifyProposal(headCommit: commit, branch: "main", dependencies: dependencies(), warnings: warnings))
    }

    /// A proposal with `count` dependencies, for a sheet that cannot fit on screen.
    static func manyDependencies(_ count: Int) -> [VerifyDependency] {
        (0 ..< count).map { index in
            VerifyDependency(
                dependencyID: "dep_many_\(index)", kind: .file, label: "src/module_\(index)/controller_\(index).cpp",
                path: "src/module_\(index)/controller_\(index).cpp", hash: "7f82a1c0de", tier: .direct,
                defaultChecked: true, optional: false
            )
        }
    }

    static func draft(dependencyCount: Int) -> VerifyDraft {
        VerifyDraft(VerifyProposal(headCommit: commit, branch: "main", dependencies: manyDependencies(dependencyCount), warnings: []))
    }
}
