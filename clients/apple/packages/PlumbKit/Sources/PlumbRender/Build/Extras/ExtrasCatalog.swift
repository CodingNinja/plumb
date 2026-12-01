import Foundation
import PlumbClient
import PlumbDesign
import Synchronization

/// What the callout decoration needs about one callout block that the text does not say: its look and the block gap
/// the last paragraph holds after the card's bottom padding. Filled by CalloutExtension while it builds the block.
public struct CalloutInfo: Sendable, Hashable {
    public var blockID: String
    public var style: CalloutStyle
    /// The space after the card (the block gap).
    public var gap: CGFloat

    public init(blockID: String, style: CalloutStyle, gap: CGFloat) {
        self.blockID = blockID
        self.style = style
        self.gap = gap
    }
}

/// The reader state the decoration needs (which fragment of the callout it is drawing) and a Sendable value cannot
/// hold: the installed document. The reader view supplies it.
public struct ExtrasHostSnapshot: Sendable {
    public var document: RenderDocument?

    public init(document: RenderDocument?) {
        self.document = document
    }
}

/// Shared between CalloutExtension (writes while building, off the main actor) and CalloutDecoration (reads while
/// drawing).
public final class ExtrasCatalog: Sendable {
    public typealias Host = @MainActor @Sendable () -> ExtrasHostSnapshot

    private struct State {
        var callouts: [String: CalloutInfo] = [:]
        var host: Host?
    }

    private let state = Mutex(State())

    public init() {}

    public func callout(for blockID: String) -> CalloutInfo? {
        state.withLock { $0.callouts[blockID] }
    }

    func record(_ info: CalloutInfo) {
        state.withLock { $0.callouts[info.blockID] = info }
    }

    /// The reader state source; set when the catalog is attached to a reader.
    public func setHost(_ host: Host?) {
        state.withLock { $0.host = host }
    }

    @MainActor var hostSnapshot: ExtrasHostSnapshot? {
        state.withLock { $0.host }?()
    }
}
