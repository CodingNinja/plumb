import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// What the Decisions and Ideas screens do with a row: open its source, show its system, copy it as an agent brief. One
/// place, so the list's context menu, the page's buttons and the menu bar all do the same thing.
@MainActor
struct KnowledgeActions {
    let repoID: String
    let documentOpening: DocumentOpening?
    let editorOpening: EditorOpening?
    let navigation: KnowledgeNavigation?

    func copy(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }

    func copyWithAnnouncement(_ text: String) {
        copy(text)
        AccessibilityNotification.Announcement(String(localized: ShellText.knowledge("knowledge.brief.copied"))).post()
    }

    // MARK: Source

    /// The reader request for a source document, nil when the source is not a document in the scope.
    func documentRequest(docUID: String?, path: String?, line: Int64?) -> DocumentOpening.Request? {
        guard documentOpening != nil else { return nil }
        return knowledgeOpenRequest(repoID: repoID, docUID: docUID, path: path, line: line)
    }

    /// The editor request for a source that is code, not a document.
    func editorRequest(docUID: String?, path: String?, line: Int64?) -> EditorOpening.Request? {
        guard editorOpening != nil, docUID == nil || docUID?.isEmpty == true, let path, !path.isEmpty else { return nil }
        return EditorOpening.Request(repoID: repoID, path: path, line: line.map(Int.init))
    }

    func canOpenSource(docUID: String?, path: String?, line: Int64?) -> Bool {
        documentRequest(docUID: docUID, path: path, line: line) != nil || editorRequest(docUID: docUID, path: path, line: line) != nil
    }

    /// Opens the source where "Open links in" and the keys held now say (nil `placement`), or exactly at `placement`.
    func openSource(docUID: String?, path: String?, line: Int64?, placement: DocumentOpening.Placement? = nil) {
        if let request = documentRequest(docUID: docUID, path: path, line: line), let documentOpening {
            if let placement { documentOpening.open(request, at: placement) } else { documentOpening(request) }
        } else if let request = editorRequest(docUID: docUID, path: path, line: line), let editorOpening {
            editorOpening(request)
        }
    }

    func openCode(_ path: String, line: Int64? = nil) {
        editorOpening?(EditorOpening.Request(repoID: repoID, path: path, line: line.map(Int.init)))
    }

    // MARK: Navigation

    func showSystem(_ key: String?) {
        guard let key, !key.isEmpty, let navigation else { return }
        navigation(.systems, key)
    }

    func showDecision(_ key: String?) {
        guard let key, !key.isEmpty, let navigation else { return }
        navigation(.decisions, key)
    }
}

/// The word of a link that opens a source: a document or code.
func knowledgeSourceTitle(docUID: String?) -> LocalizedStringResource {
    docUID == nil || docUID?.isEmpty == true ? ShellText.knowledge("knowledge.openInEditor") : ShellText.knowledge("knowledge.openSource")
}

/// The menu bar's Edit > Copy for an AI Assistant / Agent (⇧⌘C) for the decision or idea on screen: its brief. Show Implementation
/// belongs to the System page, so it stays disabled here.
struct KnowledgeBriefCommands: SystemCommandTarget {
    let copyBrief: @MainActor () -> Void

    var canCopyForAI: Bool { true }
    var canShowImplementation: Bool { false }
    func performCopyForAI() { copyBrief() }
    func performShowImplementation() {}
}

/// A button that links to another knowledge page, plain text where the host has no window to navigate in.
struct KnowledgeLinkButton: View {
    let title: String
    let hint: LocalizedStringResource
    let enabled: Bool
    let action: () -> Void

    var body: some View {
        if enabled {
            Button(action: action) { Text(verbatim: title).multilineTextAlignment(.leading) }
                .buttonStyle(.link)
                .accessibilityHint(Text(hint))
        } else {
            Text(verbatim: title)
        }
    }
}
