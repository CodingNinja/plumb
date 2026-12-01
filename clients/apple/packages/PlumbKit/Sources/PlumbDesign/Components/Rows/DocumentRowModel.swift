import Foundation

/// What a document row shows (APP_DESIGN §5.7.2). Plain values: PlumbDesign never sees a wire type, PlumbRender maps
/// onto this.
public struct DocumentRowModel: Sendable, Hashable {
    public var title: String
    /// Repository-relative path.
    public var path: String
    /// The intent's name ("Architecture").
    public var intentTitle: String
    public var family: DSIntentFamily
    public var symbol: DS.Symbol.Intent
    public var authority: DSAuthority
    public var authorityInferred: Bool
    public var freshness: DSFreshnessBand
    /// Open findings and the worst severity among them.
    public var findingCount: Int
    public var topSeverity: DSSeverity?
    /// When the document last changed; nil shows an empty age column.
    public var modified: Date?
    /// Edited and not yet committed: a 6pt accent dot and "Modified".
    public var isUncommitted: Bool
    public var isUnread: Bool
    /// Present when the document lives on another branch than the one open.
    public var otherBranch: String?

    public init(
        title: String,
        path: String,
        intentTitle: String,
        family: DSIntentFamily,
        symbol: DS.Symbol.Intent,
        authority: DSAuthority = .current,
        authorityInferred: Bool = false,
        freshness: DSFreshnessBand = .unknown,
        findingCount: Int = 0,
        topSeverity: DSSeverity? = nil,
        modified: Date? = nil,
        isUncommitted: Bool = false,
        isUnread: Bool = false,
        otherBranch: String? = nil
    ) {
        self.title = title
        self.path = path
        self.intentTitle = intentTitle
        self.family = family
        self.symbol = symbol
        self.authority = authority
        self.authorityInferred = authorityInferred
        self.freshness = freshness
        self.findingCount = findingCount
        self.topSeverity = topSeverity
        self.modified = modified
        self.isUncommitted = isUncommitted
        self.isUnread = isUnread
        self.otherBranch = otherBranch
    }

    var isSuperseded: Bool { authority == .superseded }

    /// The §5.7.2 VoiceOver sentence: "CAN Architecture, architecture document, source of truth, drifting,
    /// 2 findings (fix soon), modified 3 weeks ago, docs/architecture/can.md". Parts that do not apply are left out.
    public func spokenLabel(now: Date) -> String {
        let intent = String(format: CompositeText.string("row.a11y.intent", "%@ document"), intentTitle.lowercased())
        let authorityText = authority == .current ? nil : BasisText.label(authority).lowercased()
        let freshnessText = (freshness == .unknown || freshness == .exempt) ? nil : freshness.word.lowercased()
        var findings: String?
        if findingCount > 0 {
            let word = (topSeverity ?? .info).word.lowercased()
            findings = String(localized: "row.a11y.findings \(findingCount) \(word)", table: "Composites", bundle: .module)
        }
        let modifiedText = modified.map {
            String(format: CompositeText.string("row.a11y.modified", "modified %@"), DocumentAge(from: $0, to: now).spoken)
        }
        return CompositeText.sentence([
            title,
            intent,
            isUnread ? CompositeText.string("row.a11y.unread", "unread") : nil,
            authorityText,
            freshnessText,
            findings,
            isUncommitted ? CompositeText.string("row.a11y.uncommitted", "has uncommitted changes") : nil,
            modifiedText,
            otherBranch.map { String(format: CompositeText.string("row.a11y.branch", "on branch %@"), $0) },
            path,
        ])
    }
}

/// How the row's list selection looks.
public enum DocumentRowSelection: Sendable, Hashable {
    case none
    /// Selected in the key window: system accent fill.
    case active
    /// Selected while the window is in the background: the quiet selection fill.
    case inactive
}
