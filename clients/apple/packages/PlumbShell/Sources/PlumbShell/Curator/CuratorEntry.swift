import Foundation
import Observation
import SwiftUI

/// A window that can open "Check Plumb's Guesses" for its repository (Repository › Check Plumb's Guesses…, and the
/// "Ask AI to check" next step on a page that says "Not sure"). `WindowModel` adopts it through the model its
/// `ShellWindowRoot` registers.
@MainActor
public protocol CuratorHosting: WindowCommandTarget {
    var canCheckGuesses: Bool { get }
    func checkGuesses()
}

/// Opens the review over its window as a sheet, as Session review does: a task the person finishes, not a place.
@MainActor
@Observable
final class CuratorEntryModel {
    private(set) var review: CuratorModel?
    var isPresented: Bool {
        get { review != nil }
        set { if !newValue { review = nil } }
    }

    private let backend: Any
    private let currentRepoID: @MainActor () -> String?

    init(backend: Any, currentRepoID: @escaping @MainActor () -> String?) {
        self.backend = backend
        self.currentRepoID = currentRepoID
    }

    /// A repository must be open: suggestions belong to one repository.
    var canStart: Bool { currentRepoID() != nil }

    func begin() {
        guard let repoID = currentRepoID() else { return }
        if let review, review.repoID == repoID { return }
        review = CuratorModel(repoID: repoID, backend: backend)
    }

    func close() { review = nil }
}

/// Which entry model belongs to which window, held weakly so a closed window frees its review.
@MainActor
enum CuratorEntryRegistry {
    private static let models = NSMapTable<AnyObject, CuratorEntryModel>(keyOptions: .weakMemory, valueOptions: .weakMemory)

    static func register(_ model: CuratorEntryModel, for window: WindowModel) {
        models.setObject(model, forKey: window)
    }

    static func model(for window: WindowModel) -> CuratorEntryModel? {
        models.object(forKey: window)
    }
}

extension WindowModel: CuratorHosting {
    public var canCheckGuesses: Bool { CuratorEntryRegistry.model(for: self)?.canStart ?? false }
    public func checkGuesses() { CuratorEntryRegistry.model(for: self)?.begin() }
}

extension ShellWindowRoot {
    /// What a window creates for "Check Plumb's Guesses": the entry model, tied to the window so the menu can reach it.
    @MainActor
    static func makeCuratorEntry(window: WindowModel, backend: any ShellBackend) -> CuratorEntryModel {
        let model = CuratorEntryModel(backend: backend, currentRepoID: { [weak window] in window?.route.repo.repoID })
        CuratorEntryRegistry.register(model, for: window)
        return model
    }
}

extension EnvironmentValues {
    /// Opens "Check Plumb's Guesses" for the window's repository; nil outside a window that has it. For a page's
    /// "Ask AI to check" next step beside a "Not sure".
    @Entry var checkPlumbsGuesses: (@MainActor () -> Void)?
}

private struct CuratorEntrySheet: ViewModifier {
    @Bindable var entry: CuratorEntryModel

    func body(content: Content) -> some View {
        content
            .environment(\.checkPlumbsGuesses) { entry.begin() }
            .sheet(isPresented: $entry.isPresented) {
                if let review = entry.review {
                    VStack(spacing: 0) {
                        CuratorView(model: review)
                        Divider()
                        HStack {
                            Spacer()
                            Button { entry.close() } label: { Text(verbatim: CuratorText.close) }
                                .keyboardShortcut(.cancelAction)
                                .help(Text(verbatim: CuratorText.closeHelp))
                        }
                        .padding(10)
                    }
                    .frame(minWidth: 820, idealWidth: 1040, minHeight: 520, idealHeight: 680)
                    .id(ObjectIdentifier(review))
                }
            }
    }
}

extension View {
    /// "Check Plumb's Guesses" over this window.
    func curatorEntry(_ entry: CuratorEntryModel) -> some View {
        modifier(CuratorEntrySheet(entry: entry))
    }
}
