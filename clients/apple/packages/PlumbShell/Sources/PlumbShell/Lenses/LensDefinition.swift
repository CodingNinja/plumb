import Foundation
import PlumbClient

/// What a lens's home screen is made of (APP_DESIGN §8.6). The first entry is the landing view.
public enum HomeModule: String, Codable, Sendable, Hashable, CaseIterable {
    case today
    case criticalAndHighFindings
    case contestedSourcesOfTruth
}

/// How much technical detail a lens shows (APP_DESIGN §4.3).
public enum DetailLevel: String, Codable, Sendable, Hashable {
    case full, medium, low
}

/// Who a lens writes for; passed to AI summaries (APP_DESIGN §8.6).
public enum Audience: String, Codable, Sendable, Hashable {
    case developer, newcomer, product, lead
}

/// How loud a lens's notifications are.
public enum NotificationProfile: String, Codable, Sendable, Hashable {
    case standard, quiet
}

/// Document kinds a lens shows by default.
public struct LensDocumentFilters: Codable, Sendable, Hashable {
    public let showSessionNotes: Bool
    public let showAgentFiles: Bool

    public init(showSessionNotes: Bool, showAgentFiles: Bool) {
        self.showSessionNotes = showSessionNotes
        self.showAgentFiles = showAgentFiles
    }
}

/// A lens: a presentation layer over the same knowledge, declared as data (APP_DESIGN §4.3, §8.6). It changes
/// emphasis, never truth. `LensCatalog.validate` enforces the anti-hiding rule.
public struct LensDefinition: Codable, Sendable, Identifiable, Hashable {
    public let id: String
    /// Catalog key (Lenses.xcstrings) of the lens's name.
    public let titleKey: String
    public let home: [HomeModule]
    /// The sidebar rows in the order this lens shows them: the nine rows minus `hiddenSidebarItems`.
    public let sidebarOrder: [SidebarDestination]
    public let hiddenSidebarItems: [SidebarDestination]
    public let defaultFilters: LensDocumentFilters
    public let detailLevel: DetailLevel
    /// Term name ("findings") to catalog key in Lenses.xcstrings (APP_DESIGN §8.10).
    public let terminology: [String: String]
    public let audience: Audience
    public let notificationProfile: NotificationProfile

    public init(
        id: String,
        titleKey: String,
        home: [HomeModule],
        sidebarOrder: [SidebarDestination],
        hiddenSidebarItems: [SidebarDestination],
        defaultFilters: LensDocumentFilters,
        detailLevel: DetailLevel,
        terminology: [String: String],
        audience: Audience,
        notificationProfile: NotificationProfile
    ) {
        self.id = id
        self.titleKey = titleKey
        self.home = home
        self.sidebarOrder = sidebarOrder
        self.hiddenSidebarItems = hiddenSidebarItems
        self.defaultFilters = defaultFilters
        self.detailLevel = detailLevel
        self.terminology = terminology
        self.audience = audience
        self.notificationProfile = notificationProfile
    }

    /// The rows the sidebar shows, top to bottom: Today above the sections when the lens shows it, then each section's
    /// rows in the lens's order (what `SidebarModel` draws). Saved Findings filters are child rows and not in it.
    public var visibleSidebarOrder: [SidebarDestination] {
        var order: [SidebarDestination] = []
        if sidebarOrder.contains(.today), !hiddenSidebarItems.contains(.today) {
            order.append(.today)
        }
        for section in SidebarSection.allCases {
            // Agent Context is a lens of the one Agents row (pp-12), so it takes no row or number of its own.
            order += sidebarOrder.filter { $0.section == section && $0 != .agentContext && !hiddenSidebarItems.contains($0) }
        }
        return order
    }

    /// The rows that take a number: the first nine visible rows, ⌘1 first. Row N is what ⌘N opens.
    public var numberedSidebarRows: [SidebarDestination] { Array(visibleSidebarOrder.prefix(9)) }

    /// The ⌘ number of `destination` under this lens (1-9); nil for a hidden row, a saved filter (a child row) or a
    /// row below the ninth.
    public func shortcutNumber(of destination: SidebarDestination) -> Int? {
        numberedSidebarRows.firstIndex(of: destination).map { $0 + 1 }
    }

    /// The row's title under this lens (the lens may rename Findings).
    public func title(of destination: SidebarDestination) -> LocalizedStringResource {
        if case .findings(nil) = destination, let term = term("findings") {
            return term
        }
        return destination.title
    }

    /// The lens's name.
    public var title: LocalizedStringResource {
        ShellText.resource(String.LocalizationValue(titleKey), table: LensCatalog.table)
    }

    /// The lens's word for `term` ("findings"), or nil when the lens does not rename it.
    public func term(_ term: String) -> LocalizedStringResource? {
        terminology[term].map { ShellText.resource(String.LocalizationValue($0), table: LensCatalog.table) }
    }

    /// Whether Today shows an item of `kind` and `severity` under this lens. Critical and High items and
    /// contested sources of truth are always shown: a lens may rephrase them, never drop them (APP_DESIGN §4.3).
    public func showsInToday(kind: TodayItemKind, severity: Severity?) -> Bool {
        if severity == .critical || severity == .high {
            return true
        }
        if kind == .conflict || kind == .instructionConflict {
            return true
        }
        if kind == .sessionReceipt {
            return defaultFilters.showSessionNotes
        }
        return true
    }

    /// `showsInToday(kind:severity:)` for a wire item.
    public func showsInToday(_ item: TodayItem) -> Bool {
        showsInToday(kind: item.kind, severity: item.severity)
    }
}

// MARK: - JSON names of the sidebar rows

extension SidebarDestination {
    private static let jsonNames: [(String, SidebarDestination)] = [
        ("today", .today), ("systems", .systems), ("decisions", .decisions), ("ideas", .ideas), ("documents", .documents),
        ("agentContext", .agentContext), ("timeline", .timeline), ("agents", .agents), ("findings", .findings(nil)),
    ]

    var lensName: String {
        Self.jsonNames.first { $0.1 == self }?.0 ?? "findings"
    }

    init?(lensName: String) {
        guard let row = Self.jsonNames.first(where: { $0.0 == lensName })?.1 else { return nil }
        self = row
    }
}

extension LensDefinition {
    private enum CodingKeys: String, CodingKey {
        case id, titleKey, home, sidebarOrder, hiddenSidebarItems, defaultFilters, detailLevel, terminology, audience, notificationProfile
    }

    private static func rows(_ names: [String], in container: KeyedDecodingContainer<CodingKeys>, key: CodingKeys) throws -> [SidebarDestination] {
        try names.map { name in
            guard let row = SidebarDestination(lensName: name) else {
                throw DecodingError.dataCorruptedError(forKey: key, in: container, debugDescription: "unknown sidebar row \(name)")
            }
            return row
        }
    }

    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        try self.init(
            id: c.decode(String.self, forKey: .id),
            titleKey: c.decode(String.self, forKey: .titleKey),
            home: c.decode([HomeModule].self, forKey: .home),
            sidebarOrder: Self.rows(c.decode([String].self, forKey: .sidebarOrder), in: c, key: .sidebarOrder),
            hiddenSidebarItems: Self.rows(c.decode([String].self, forKey: .hiddenSidebarItems), in: c, key: .hiddenSidebarItems),
            defaultFilters: c.decode(LensDocumentFilters.self, forKey: .defaultFilters),
            detailLevel: c.decode(DetailLevel.self, forKey: .detailLevel),
            terminology: c.decode([String: String].self, forKey: .terminology),
            audience: c.decode(Audience.self, forKey: .audience),
            notificationProfile: c.decode(NotificationProfile.self, forKey: .notificationProfile)
        )
    }

    public func encode(to encoder: any Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id, forKey: .id)
        try c.encode(titleKey, forKey: .titleKey)
        try c.encode(home, forKey: .home)
        try c.encode(sidebarOrder.map(\.lensName), forKey: .sidebarOrder)
        try c.encode(hiddenSidebarItems.map(\.lensName), forKey: .hiddenSidebarItems)
        try c.encode(defaultFilters, forKey: .defaultFilters)
        try c.encode(detailLevel, forKey: .detailLevel)
        try c.encode(terminology, forKey: .terminology)
        try c.encode(audience, forKey: .audience)
        try c.encode(notificationProfile, forKey: .notificationProfile)
    }
}
