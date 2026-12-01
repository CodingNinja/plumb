import AppKit
import Observation
import UniformTypeIdentifiers

/// The Change Report that is open, so File > Export Change Report… knows what to save. One report at a time per app.
@MainActor
@Observable
final class ChangeReportCoordinator {
    static let shared = ChangeReportCoordinator()

    private(set) var current: ChangeReportModel?

    var canExport: Bool { current?.report != nil }

    func opened(_ model: ChangeReportModel) { current = model }

    func closed(_ model: ChangeReportModel) {
        if current === model { current = nil }
    }

    /// Asks where to save, then writes the report as Markdown.
    func export() {
        guard let model = current, let report = model.report else {
            let alert = NSAlert()
            alert.messageText = ChangeReportText.plain("cr.export.nothing")
            alert.runModal()
            return
        }
        Task { @MainActor in
            await model.loadLines()
            let text = ChangeReportMarkdown.render(report, lines: model.lines)
            let panel = NSSavePanel()
            panel.allowedContentTypes = [UTType(filenameExtension: "md") ?? .plainText]
            let stem = (report.path as NSString).lastPathComponent.replacingOccurrences(of: ".md", with: "")
            panel.nameFieldStringValue = stem + " change report.md"
            panel.canCreateDirectories = true
            panel.title = ChangeReportText.plain("cr.export.panel")
            guard panel.runModal() == .OK, let url = panel.url else { return }
            do {
                try text.write(to: url, atomically: true, encoding: .utf8)
            } catch {
                let alert = NSAlert()
                alert.messageText = ChangeReportText.plain("cr.export.failed")
                alert.informativeText = ChangeReportText.plain("cr.export.failed.next")
                alert.runModal()
            }
        }
    }
}
