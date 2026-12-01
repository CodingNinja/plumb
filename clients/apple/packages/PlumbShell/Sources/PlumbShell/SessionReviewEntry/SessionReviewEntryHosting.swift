import Foundation
import PlumbClient
import SwiftUI

/// A window that can open Session review (Repository › Review Agent Session…). `WindowModel` adopts it, through the
/// model its `ShellWindowRoot` registers.
@MainActor
public protocol SessionReviewHosting: WindowCommandTarget {
    var canReviewAgentSession: Bool { get }
    func reviewAgentSession()
    var canExplainSessionTurn: Bool { get }
    func explainSessionTurn()
    var canGoToPreviousSessionTurn: Bool { get }
    var canGoToNextSessionTurn: Bool { get }
    func goToPreviousSessionTurn()
    func goToNextSessionTurn()
}

/// Which entry model belongs to which window, held weakly so a closed window frees its review.
@MainActor
enum SessionReviewEntryRegistry {
    private static let models = NSMapTable<AnyObject, SessionReviewEntryModel>(keyOptions: .weakMemory, valueOptions: .weakMemory)

    static func register(_ model: SessionReviewEntryModel, for window: WindowModel) {
        models.setObject(model, forKey: window)
    }

    static func model(for window: WindowModel) -> SessionReviewEntryModel? {
        models.object(forKey: window)
    }
}

extension WindowModel: SessionReviewHosting {
    private var sessionReviewEntry: SessionReviewEntryModel? { SessionReviewEntryRegistry.model(for: self) }

    public var canReviewAgentSession: Bool { sessionReviewEntry?.canStart ?? false }
    public func reviewAgentSession() { sessionReviewEntry?.begin() }
    public var canExplainSessionTurn: Bool { sessionReviewEntry?.canExplain ?? false }
    public func explainSessionTurn() { sessionReviewEntry?.explain() }
    public var canGoToPreviousSessionTurn: Bool { sessionReviewEntry?.canGoPrevious ?? false }
    public var canGoToNextSessionTurn: Bool { sessionReviewEntry?.canGoNext ?? false }
    public func goToPreviousSessionTurn() { sessionReviewEntry?.goPrevious() }
    public func goToNextSessionTurn() { sessionReviewEntry?.goNext() }
}

extension ShellWindowRoot {
    /// What a window creates for Session review: the entry model, tied to the window so the menu can reach it.
    @MainActor
    static func makeSessionReviewEntry(window: WindowModel, backend: any ShellBackend) -> SessionReviewEntryModel {
        let model = SessionReviewEntryModel(backend: backend, currentRepoID: { [weak window] in window?.route.repo.repoID })
        SessionReviewEntryRegistry.register(model, for: window)
        return model
    }
}

private struct SessionReviewEntrySheet: ViewModifier {
    @Bindable var entry: SessionReviewEntryModel

    func body(content: Content) -> some View {
        content
            // The Review button of a session on the Agents page (as-06) opens the review of that session's file.
            .environment(\.reviewAgentSession) { receipt in
                entry.begin(sessionID: receipt.sessionID, repoID: receipt.repoID)
            }
            .sheet(isPresented: Binding(get: { entry.isPresented }, set: { entry.isPresented = $0 })) {
                switch entry.phase {
                case .closed:
                    EmptyView()
                case let .picking(picker):
                    SessionReviewEntryPicker(
                        picker: picker, open: { entry.open(path: $0) }, retry: { entry.reload() }, cancel: { entry.close() }
                    )
                case let .reviewing(review):
                    VStack(spacing: 0) {
                        SessionReviewView(model: review)
                        Divider()
                        HStack {
                            Spacer()
                            Button { entry.close() } label: { Text(verbatim: SessionReviewEntryText.close) }
                                .keyboardShortcut(.cancelAction)
                                .help(Text(verbatim: SessionReviewEntryText.closeHelp))
                        }
                        .padding(10)
                    }
                    .frame(minWidth: 980, idealWidth: 1180, minHeight: 600, idealHeight: 720)
                    .id(ObjectIdentifier(review))
                }
            }
    }
}

extension View {
    /// Session review over this window: the picker, the review, and the Agents page's Review button.
    func sessionReviewEntry(_ entry: SessionReviewEntryModel) -> some View {
        modifier(SessionReviewEntrySheet(entry: entry))
    }
}
