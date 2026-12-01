import os

/// os_signposts for the shell (pf-10): one `page` interval each time the window shows a page, from the moment the
/// destination changes to the next turn of the main run loop, after SwiftUI has laid out and drawn the new page. With
/// `PlumbSignposts` (subsystem `app.plumb.client`: `request`, `response`, `decode`) a trace of opening a page reads in
/// order: page asked for, request sent, answer back, decoded, first frame drawn. Subsystem `app.plumb.shell`,
/// category `pages`; see tools/perf/app/README.md. Free when no trace is recording.
@MainActor
enum ShellSignposts {
    static let subsystem = "app.plumb.shell"
    private static let pages = OSSignposter(subsystem: subsystem, category: "pages")

    /// The window switched to `destination`. The page's kind ("documents", "file") is public in the trace; a file or
    /// folder path stays private.
    static func pageOpened(_ destination: SidebarDestination) {
        guard pages.isEnabled else { return }
        let kind = String(describing: destination).prefix { $0 != "(" }
        let id = pages.makeSignpostID()
        let state = pages.beginInterval("page", id: id, "\(String(kind), privacy: .public)")
        DispatchQueue.main.async { pages.endInterval("page", state) }
    }
}
