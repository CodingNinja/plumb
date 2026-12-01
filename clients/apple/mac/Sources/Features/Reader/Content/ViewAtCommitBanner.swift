import AppKit
import PlumbClient
import PlumbDesign
import PlumbShell
import SwiftUI

/// The sepia strip over a document read as of a past commit: says plainly that this is not today's version, and how to
/// go back (button, Esc).
struct ViewAtCommitBanner: View {
    let model: ReaderWindowModel
    let commit: String
    @State private var when: Date?

    private var shortID: String { String(commit.prefix(7)) }

    private var message: String {
        if let when {
            return ViewAtCommitText.format("viewAtCommit.banner.dated", when.formatted(date: .abbreviated, time: .shortened), shortID)
        }
        return ViewAtCommitText.format("viewAtCommit.banner", shortID)
    }

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Image(systemName: "clock.arrow.circlepath")
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            Text(verbatim: message)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button(ViewAtCommitText.string("viewAtCommit.back")) { returnToToday() }
                .keyboardShortcut(.cancelAction)
                .help(ViewAtCommitText.string("viewAtCommit.back.help"))
                .accessibilityIdentifier("reader.viewAtCommit.back")
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgReaderArchival)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(message)
        .accessibilityIdentifier("reader.viewAtCommit.banner")
        .task(id: commit) { await loadDate() }
    }

    private func returnToToday() {
        let window = NSApp.keyWindow
        model.openInNewWindow(ViewAtCommitRoutes.today(of: model.route))
        window?.close()
    }

    private func loadDate() async {
        guard let repoID = model.repoID, let uid = model.session.target?.docUID else { return }
        let params = DocumentsVersionAtParams(
            scope: Scope(repoID: repoID, kind: .default), docUID: uid, commit: commit, limit: 1)
        if let version = try? await model.app.client.api.documentsVersionAt(params) { when = version.at }
    }
}

/// Strings of the "view at this commit" banner (Resources/ViewAtCommit.xcstrings).
enum ViewAtCommitText {
    static func string(_ key: String) -> String {
        Bundle.main.localizedString(forKey: key, value: nil, table: "ViewAtCommit")
    }

    static func format(_ key: String, _ arguments: CVarArg...) -> String {
        String(format: string(key), locale: .current, arguments: arguments)
    }
}
