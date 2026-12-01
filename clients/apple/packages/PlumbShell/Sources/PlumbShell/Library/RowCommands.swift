import AppKit
import PlumbClient
import QuickLook
import SwiftUI

// What every list of things offers on a row, so Documents, Timeline, Findings, Decisions, Ideas and Systems behave
// alike (qa-04): a right-click menu with the Mac's usual items, ⌘C (Edit > Copy Link) for the selected row, Space for
// Quick Look on a document, and a document that can be dragged out to Finder or another app. The pieces here are the
// shared ones; each screen decides which rows have which.

// MARK: The repository on this Mac

private struct RepositoryLocalRootKey: EnvironmentKey {
    static let defaultValue: String? = nil
}

extension EnvironmentValues {
    /// The repository's checkout on this Mac (sent only to a client with the `local_files` capability); nil without one.
    /// Show in Finder, Quick Look and dragging a document out need it and are absent, never disabled, without it.
    var repositoryLocalRoot: String? {
        get { self[RepositoryLocalRootKey.self] }
        set { self[RepositoryLocalRootKey.self] = newValue }
    }
}

enum LocalFiles {
    /// The file a repository-relative path is on this Mac, nil without a local checkout.
    static func url(root: String?, path: String?) -> URL? {
        guard let root, !root.isEmpty, let path, !path.isEmpty else { return nil }
        return URL(fileURLWithPath: root, isDirectory: true).appending(path: path)
    }

    @MainActor static func reveal(_ url: URL) {
        NSWorkspace.shared.activateFileViewerSelecting([url])
    }
}

// MARK: ⌘C copies a link

/// The object Edit > Copy Link (⌘C) copies a `plumb://` link for while a list is in front: the selected row's link.
@MainActor
@Observable
final class ListLinkTarget: CopyLinkTarget {
    var plumbLink: PlumbLink?
}

private struct ProvidesCopyLink: ViewModifier {
    let link: PlumbLink?
    @State private var target = ListLinkTarget()

    func body(content: Content) -> some View {
        content
            .focusedSceneValue(\.copyLinkTarget, target)
            .onChange(of: link, initial: true) { _, new in target.plumbLink = new }
    }
}

extension View {
    /// Makes ⌘C (Edit > Copy Link) copy `link`, the link of the selected row; nothing to copy when it is nil.
    func copiesLink(of link: PlumbLink?) -> some View {
        modifier(ProvidesCopyLink(link: link))
    }
}

/// "Copy Link" in a context menu (nothing when the row has no link).
struct CopyLinkMenuItem: View {
    let link: PlumbLink?

    var body: some View {
        if let link {
            Button { copyToPasteboard(link.url.absoluteString) } label: { Text(ShellText.library("library.menu.copyLink")) }
        }
    }
}

// MARK: Space is Quick Look

private struct QuickLooksOnSpace: ViewModifier {
    @Binding var preview: URL?
    let url: () -> URL?

    func body(content: Content) -> some View {
        content
            .quickLookPreview($preview)
            .onKeyPress(.space, phases: .down) { _ in
                guard let url = url() else { return .ignored }
                preview = url
                return .handled
            }
    }
}

extension View {
    /// Space opens `url()` (the selected document's file) in Quick Look; ignored when it is nil. The menu item sets `preview` too.
    func quickLooks(_ preview: Binding<URL?>, url: @escaping () -> URL?) -> some View {
        modifier(QuickLooksOnSpace(preview: preview, url: url))
    }
}

// MARK: Dragging a document out

extension View {
    /// A document that can be dragged to Finder, Mail or another app: its file. Nothing without a local checkout.
    @ViewBuilder func draggableFile(_ url: URL?) -> some View {
        if let url { onDrag { NSItemProvider(contentsOf: url) ?? NSItemProvider(object: url as NSURL) } } else { self }
    }
}

// MARK: Plain text a person can paste

/// What "Copy for an AI Assistant" copies for a document: where it is and what it says, so an assistant can find it.
enum DocumentBrief {
    static func text(title: String, path: String, summary: String?, root: String?, link: PlumbLink?) -> String {
        var lines = [title, LocalFiles.url(root: root, path: path)?.path ?? path]
        if let summary, !summary.isEmpty { lines.append(summary) }
        if let link { lines.append(link.url.absoluteString) }
        return lines.joined(separator: "\n")
    }
}
