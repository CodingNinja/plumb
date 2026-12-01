import Foundation

/// Short names for the reader's view modes, so the toolbar's segmented control fits at the window's minimum width
/// (PO, b2-40): "Reader", "Source", "Changes". The full names stay in the View menu and the control's tooltip.
public enum ReaderModeLabels {
    /// The short segment title of a mode's raw value (`rendered`, `source`, `changesSinceVerified`).
    public static func short(_ rawValue: String) -> String {
        switch rawValue {
        case "rendered": FolderText.text("reader.mode.short.rendered")
        case "source": FolderText.text("reader.mode.short.source")
        case "changesSinceVerified": FolderText.text("reader.mode.short.changes")
        default: rawValue
        }
    }

    /// The control's tooltip: what each segment shows, in full.
    public static var help: String { FolderText.text("reader.mode.help") }
}
