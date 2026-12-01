import PlumbClient
import SwiftUI

/// A window that can show "Why did it say no?" (⇧⌘R). `WindowModel` adopts it; it needs one repository, so in "All
/// repositories" the command is disabled.
@MainActor
public protocol RefusalReportHosting: WindowCommandTarget {
    var isRefusalReportVisible: Bool { get set }
    var canShowRefusalReport: Bool { get }
    func showRefusalReport(text: String)
}

public extension RefusalReportHosting {
    func showRefusalReport() { showRefusalReport(text: "") }
}

extension WindowModel: RefusalReportHosting {
    public var canShowRefusalReport: Bool { route.repo.repoID != nil }

    public func showRefusalReport(text: String) {
        guard canShowRefusalReport else { return }
        refusalReportText = text
        isRefusalReportVisible = true
    }
}

/// Owns the model of one opening of the sheet: a new model each time, so it starts empty (or with the selected text).
struct RefusalReportHost: View {
    @State private var model: RefusalReportModel
    let close: () -> Void

    init(scope: Scope, text: String, environment: ShellEnvironment, close: @escaping () -> Void) {
        _model = State(initialValue: RefusalReportModel(scope: scope, environment: environment, text: text))
        self.close = close
    }

    var body: some View {
        RefusalReportSheet(model: model, close: close)
    }
}

extension View {
    /// Presents "Why did it say no?" over the window's repository while `window.isRefusalReportVisible`.
    func refusalReport(window: WindowModel, environment: ShellEnvironment) -> some View {
        sheet(isPresented: Binding(get: { window.isRefusalReportVisible }, set: { window.isRefusalReportVisible = $0 })) {
            if let repoID = window.route.repo.repoID {
                RefusalReportHost(
                    scope: window.scope.scope(repoID: repoID), text: window.refusalReportText, environment: environment,
                    close: { window.isRefusalReportVisible = false }
                )
            }
        }
    }
}
