import CoreGraphics
import Foundation
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

public extension AttachmentKind {
    /// An open task's read-only square (APP_DESIGN §5.3.2).
    static let taskOpen = AttachmentKind(rawValue: "task.open")
    /// A done task's filled checkmark square.
    static let taskDone = AttachmentKind(rawValue: "task.done")
}

/// Draws a task list item's marker: `square` or `checkmark.square.fill` in accent, read-only (§5.3.2). The builder
/// puts an inline attachment character with a `.taskOpen` / `.taskDone` descriptor where the bullet would be.
public struct TaskMarkerAttachmentProvider: RenderAttachmentProvider {
    /// The object replacement character an attachment run holds.
    public static let attachmentCharacter = "\u{FFFC}"

    public let kind: AttachmentKind
    public let isDone: Bool

    public init(done: Bool) {
        isDone = done
        kind = done ? .taskDone : .taskOpen
    }

    /// The SF Symbol for the state.
    public var symbolName: String { isDone ? "checkmark.square.fill" : "square" }

    /// What VoiceOver says for the marker.
    public var accessibilityLabel: String {
        isDone
            ? String(localized: "task.done", table: "RenderBuild", bundle: .module)
            : String(localized: "task.open", table: "RenderBuild", bundle: .module)
    }

    /// The marker is a square one body size wide, so the item's text starts where a bullet's would.
    public static func size(for context: RenderContext) -> CGSize {
        let side = DSReaderTypography(baseSize: context.baseSize, style: context.style == .editorial ? .editorial : .technical).spec(.listItem).size
        return CGSize(width: side, height: side)
    }

    @MainActor public func size(for _: AttachmentDescriptor, width _: CGFloat, context: RenderContext) -> CGSize {
        Self.size(for: context)
    }

    #if os(macOS)
        @MainActor public func makeView(for _: AttachmentDescriptor, context: RenderContext) -> NSView {
            let side = Self.size(for: context).width
            let image = NSImage(systemSymbolName: symbolName, accessibilityDescription: accessibilityLabel)?
                .withSymbolConfiguration(NSImage.SymbolConfiguration(pointSize: side, weight: .regular))
            let view = NSImageView(frame: CGRect(origin: .zero, size: Self.size(for: context)))
            view.image = image
            view.contentTintColor = DSPlatformColor.ds.accent
            view.imageScaling = .scaleProportionallyDown
            view.setAccessibilityLabel(accessibilityLabel)
            return view
        }
    #endif
}

public extension RenderExtensions {
    /// The core reader's own attachment providers (task markers). The standard composition (m6b-26) includes them.
    static let core = RenderExtensions(attachmentProviders: [TaskMarkerAttachmentProvider(done: false), TaskMarkerAttachmentProvider(done: true)])
}
