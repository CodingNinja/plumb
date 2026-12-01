import PlumbClient
import SwiftUI

/// The hosts of the knowledge screens (the designed Systems, Decisions and Ideas of
/// b2-07): each owns the models of the window's repository and scope, and the window gives it a new identity when
/// either changes, so a new scope gets new models (as the Documents host does).
struct SystemsHost: View {
    @State private var model: KnowledgeListModel<SystemRow>
    @State private var detail: KnowledgeDetailModel<SystemsGetResult>
    @State private var decisionDetail: KnowledgeDetailModel<DecisionsGetResult>
    private let scope: Scope
    private let backend: any ShellBackend
    private let documentOpening: DocumentOpening?
    private let editorOpening: EditorOpening?

    init(scope: Scope, environment: ShellEnvironment) {
        self.scope = scope
        backend = environment.backend
        documentOpening = environment.documentOpening
        editorOpening = environment.editorOpening
        _model = State(initialValue: KnowledgeListModel(
            repoID: scope.repoID, backend: environment.backend, autoLoadLimit: KnowledgeFetch.designedAutoLoad,
            fetch: KnowledgeFetch.systems(scope: scope, backend: environment.backend, limit: KnowledgeFetch.designedPageLimit)))
        _detail = State(initialValue: KnowledgeDetailModel(fetch: KnowledgeFetch.systemDetail(scope: scope, backend: environment.backend)))
        _decisionDetail = State(initialValue: KnowledgeDetailModel(fetch: KnowledgeFetch.decisionDetail(scope: scope, backend: environment.backend)))
    }

    var body: some View {
        SystemsScreen(
            model: model, detail: detail, repoID: scope.repoID, documentOpening: documentOpening, editorOpening: editorOpening,
            mapScope: scope, mapBackend: backend)
            .environment(\.nestedDecisionModel, decisionDetail)
            .followsProfileWording()
            .task { model.start() }
            .onDisappear { model.stop() }
    }
}

struct DecisionsHost: View {
    @State private var model: KnowledgeListModel<DecisionRow>
    @State private var detail: KnowledgeDetailModel<DecisionsGetResult>
    @State private var watches: DecisionWatchModel
    private let scope: Scope
    private let documentOpening: DocumentOpening?
    private let editorOpening: EditorOpening?

    init(scope: Scope, environment: ShellEnvironment) {
        self.scope = scope
        documentOpening = environment.documentOpening
        editorOpening = environment.editorOpening
        _model = State(initialValue: KnowledgeListModel(
            repoID: scope.repoID, backend: environment.backend, autoLoadLimit: KnowledgeFetch.designedAutoLoad,
            fetch: KnowledgeFetch.decisions(scope: scope, backend: environment.backend, limit: KnowledgeFetch.designedPageLimit)))
        let fetch = KnowledgeFetch.decisionDetail(scope: scope, backend: environment.backend)
        _detail = State(initialValue: KnowledgeDetailModel(fetch: fetch))
        _watches = State(initialValue: DecisionWatchModel(
            repoID: scope.repoID, backend: environment.backend, writeMeta: environment.writeMeta, read: fetch))
    }

    var body: some View {
        DecisionsScreen(
            model: model, detail: detail, repoID: scope.repoID, documentOpening: documentOpening, editorOpening: editorOpening,
            watches: watches)
            .followsProfileWording()
            .task { model.start() }
            .onDisappear { model.stop() }
    }
}

struct IdeasHost: View {
    @State private var model: KnowledgeListModel<IdeaRow>
    @State private var decisionDetail: KnowledgeDetailModel<DecisionsGetResult>
    private let scope: Scope
    private let documentOpening: DocumentOpening?
    private let editorOpening: EditorOpening?

    init(scope: Scope, environment: ShellEnvironment) {
        self.scope = scope
        documentOpening = environment.documentOpening
        editorOpening = environment.editorOpening
        _model = State(initialValue: KnowledgeListModel(
            repoID: scope.repoID, backend: environment.backend, autoLoadLimit: KnowledgeFetch.designedAutoLoad,
            fetch: KnowledgeFetch.ideas(scope: scope, backend: environment.backend, limit: KnowledgeFetch.designedPageLimit)))
        _decisionDetail = State(initialValue: KnowledgeDetailModel(fetch: KnowledgeFetch.decisionDetail(scope: scope, backend: environment.backend)))
    }

    var body: some View {
        IdeasScreen(
            model: model, repoID: scope.repoID, documentOpening: documentOpening, editorOpening: editorOpening)
            .environment(\.nestedDecisionModel, decisionDetail)
            .followsProfileWording()
            .task { model.start() }
            .onDisappear { model.stop() }
    }
}

extension SidebarDestination {
    /// True for the rows that have a basic list screen from a daemon list op (b2-11). Findings' saved filters and
    /// every other row keep their own screen or the "not built yet" note.
    var hasBasicListScreen: Bool {
        switch self {
        case .systems, .decisions, .ideas, .agentContext, .findings(nil), .findings(.safeToArchive): true
        default: false
        }
    }
}
