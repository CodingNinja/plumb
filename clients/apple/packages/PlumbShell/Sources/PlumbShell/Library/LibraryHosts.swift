import PlumbClient
import SwiftUI

/// Owns the `DocumentsModel` of the window's repository and scope; the window gives it a new identity when either
/// changes, so a new scope gets a new model.
struct DocumentsHost: View {
    @State private var model: DocumentsModel
    private let repoName: String?
    private let documentOpening: DocumentOpening?
    private let localRoot: String?
    private let now: Date
    private let readerClient: PlumbClient?

    init(scope: Scope, repoName: String?, localRoot: String? = nil, environment: ShellEnvironment) {
        _model = State(initialValue: DocumentsModel(scope: scope, backend: environment.backend))
        self.repoName = repoName
        self.localRoot = localRoot
        documentOpening = environment.documentOpening
        readerClient = (environment.backend as? PlumbClientShellBackend)?.client
        now = environment.clock.now()
    }

    var body: some View {
        DocumentsDestination(model: model, repoName: repoName, documentOpening: documentOpening, localRoot: localRoot, readerClient: readerClient, now: now)
            .followsProfileWording()
            .task { model.start() }
            .onDisappear { model.stop() }
    }
}

/// Owns the `TimelineModel` of the window's repository and scope.
struct TimelineHost: View {
    @State private var model: TimelineModel
    private let environment: ShellEnvironment

    init(scope: Scope, environment: ShellEnvironment) {
        _model = State(initialValue: TimelineModel(scope: scope, backend: environment.backend))
        self.environment = environment
    }

    var body: some View {
        TimelineDestination(model: model, documentOpening: environment.documentOpening, now: environment.clock.now())
            .task { model.start() }
            .onDisappear { model.stop() }
    }
}
