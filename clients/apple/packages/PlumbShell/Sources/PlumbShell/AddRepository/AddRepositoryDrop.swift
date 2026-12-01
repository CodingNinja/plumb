import AppKit
import PlumbDesign
import SwiftUI
import UniformTypeIdentifiers

/// What a drag of files over Plumb may do. A drop is accepted only when everything dragged is a folder; anything else
/// is refused, and the pointer shows the system's not-allowed cursor (never silently ignored).
public enum AddRepositoryDrop {
    public enum Verdict: Equatable, Sendable {
        case accept([URL])
        case refuse
    }

    /// Folders only: every item must be a file URL that names a folder. A file, a web address or a mix is refused, as
    /// is an empty drag.
    public static func verdict(for urls: [URL], isFolder: (URL) -> Bool = Self.isFolderOnDisk) -> Verdict {
        guard !urls.isEmpty, urls.allSatisfy({ $0.isFileURL && isFolder($0) }) else { return .refuse }
        return .accept(urls)
    }

    public static func isFolderOnDisk(_ url: URL) -> Bool {
        (try? url.resourceValues(forKeys: [.isDirectoryKey]).isDirectory) ?? false
    }

    /// What is being dragged right now (the drag pasteboard can be read while the drag is over the window).
    @MainActor
    static func draggedURLs() -> [URL] {
        let objects = NSPasteboard(name: .drag).readObjects(
            forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]
        )
        return (objects as? [URL]) ?? []
    }
}

/// The window's drop target for folders.
@MainActor
private struct AddRepositoryDropDelegate: DropDelegate {
    @Binding var isTargeted: Bool
    let origin: AddRepositoryOrigin?
    let opening: (@MainActor (String) -> Void)?
    /// A dropped Claude Code session file (`.jsonl`): opens Session review. Nil where there is no review to open.
    var sessionFiles: (@MainActor ([URL]) -> Bool)?
    /// Said on screen when a session file was dropped but the window shows All repositories, so nothing opened.
    @Binding var notice: String?

    func validateDrop(info: DropInfo) -> Bool {
        info.hasItemsConforming(to: [.fileURL])
    }

    func dropEntered(info: DropInfo) { isTargeted = true }
    func dropExited(info: DropInfo) { isTargeted = false }

    func dropUpdated(info: DropInfo) -> DropProposal? {
        if sessionFiles != nil, SessionReviewEntryModel.acceptsDrop(AddRepositoryDrop.draggedURLs()) {
            return DropProposal(operation: .copy)
        }
        let acceptable = AddRepositoryCoordinator.shared.isConfigured
            && AddRepositoryDrop.verdict(for: AddRepositoryDrop.draggedURLs()) != .refuse
        return DropProposal(operation: acceptable ? .copy : .forbidden)
    }

    private func showNotice(_ text: String) {
        notice = text
        let binding = $notice
        Task { @MainActor in
            try? await Task.sleep(for: .seconds(4))
            if binding.wrappedValue == text { binding.wrappedValue = nil }
        }
    }

    func performDrop(info: DropInfo) -> Bool {
        isTargeted = false
        if let sessionFiles, SessionReviewEntryModel.acceptsDrop(AddRepositoryDrop.draggedURLs()) {
            let opened = sessionFiles(AddRepositoryDrop.draggedURLs())
            if !opened { showNotice(SessionReviewEntryText.dropNeedsRepo) }
            return opened
        }
        guard case let .accept(folders) = AddRepositoryDrop.verdict(for: AddRepositoryDrop.draggedURLs()) else { return false }
        if let origin {
            AddRepositoryCoordinator.shared.add(folders: folders, from: origin, opening: opening)
        } else {
            AddRepositoryCoordinator.shared.add(folders: folders, opening: opening)
        }
        return true
    }
}

private struct AddRepositoryDropTarget: ViewModifier {
    var origin: AddRepositoryOrigin?
    let opening: (@MainActor (String) -> Void)?
    var sessionFiles: (@MainActor ([URL]) -> Bool)?
    @State private var isTargeted = false
    @State private var notice: String?

    func body(content: Content) -> some View {
        content
            .onDrop(of: [.fileURL], delegate: AddRepositoryDropDelegate(isTargeted: $isTargeted, origin: origin, opening: opening, sessionFiles: sessionFiles, notice: $notice))
            .overlay {
                let isSession = sessionFiles != nil && SessionReviewEntryModel.acceptsDrop(AddRepositoryDrop.draggedURLs())
                if isTargeted && (isSession || AddRepositoryDrop.verdict(for: AddRepositoryDrop.draggedURLs()) != .refuse) {
                    ZStack {
                        RoundedRectangle(cornerRadius: DS.Radius.m).strokeBorder(Color.ds.accent, lineWidth: 3).padding(DS.Space.xs)
                        Text(isSession ? SessionReviewEntryText.dropHint : AddRepositoryText.resource("addrepo.drop.hint"))
                            .font(.ds.headline)
                            .padding(.horizontal, DS.Space.l).padding(.vertical, DS.Space.s)
                            .background(.regularMaterial, in: Capsule())
                    }
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                }
            }
            .overlay {
                if let notice {
                    Text(notice)
                        .font(.ds.headline)
                        .padding(.horizontal, DS.Space.l).padding(.vertical, DS.Space.s)
                        .background(.regularMaterial, in: Capsule())
                        .allowsHitTesting(false)
                        .accessibilityLabel(Text(notice))
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(AddRepositoryText.resource("addrepo.drop.a11y")))
    }
}

public extension View {
    /// Makes this view a target for dropping folders to add them to Plumb. `opening` shows the first added repository
    /// in this window when the window is empty; otherwise the shared rule decides (AddRepositoryWindowRule).
    func addRepositoryDropTarget(
        opening: (@MainActor (String) -> Void)? = nil, sessionFiles: (@MainActor ([URL]) -> Bool)? = nil
    ) -> some View {
        modifier(AddRepositoryDropTarget(opening: opening, sessionFiles: sessionFiles))
    }

    /// The same drop target for a place other than a window (Settings › Repositories: `.settings` selects the added
    /// repository there and opens no window).
    func addRepositoryDropTarget(from origin: AddRepositoryOrigin, opening: @escaping @MainActor (String) -> Void) -> some View {
        modifier(AddRepositoryDropTarget(origin: origin, opening: opening))
    }
}
