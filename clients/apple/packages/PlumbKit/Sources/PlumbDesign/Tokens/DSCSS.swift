import Foundation

/// The colour tokens as CSS custom properties (`--ds-*`) for the Mermaid theme (APP_DESIGN §5.4). Values come from the
/// same generated table as the asset catalog, so the diagram and the app never drift apart.
public enum DSCSS {
    public enum Variant: CaseIterable, Sendable {
        case light, dark, lightHighContrast, darkHighContrast
    }

    /// `bg.readerArchival` becomes `--ds-bg-readerArchival`.
    public static func propertyName(for token: String) -> String {
        "--ds-" + token.replacingOccurrences(of: ".", with: "-")
    }

    /// The semantic aliases, as `(alias, base token)`: the same `->` rows `Color.ds` exposes.
    public static let aliases: [(alias: String, base: String)] = [
        ("freshness.fresh", "signal.ok"), ("freshness.drifting", "signal.watch"), ("freshness.stale", "signal.act"),
        ("freshness.unknown", "label.tertiary"),
        ("severity.critical", "signal.urgent"), ("severity.high", "signal.act"), ("severity.medium", "signal.watch"),
        ("severity.low", "signal.low"), ("severity.info", "label.tertiary"),
        ("validity.drifted", "signal.watch"), ("validity.evidenceBroken", "signal.act"), ("validity.suspected", "signal.watch"),
        ("signal.neutral", "label.tertiary"), ("attested", "label.secondary"),
    ]

    /// One declaration per token and alias, in table order: `--ds-bg-window: #F5F5F7;`.
    public static func variables(for variant: Variant) -> String {
        var lines = DSColorTable.rows.map { row in
            "\(propertyName(for: row.token)): \(cssColor(row.value(for: variant)));"
        }
        lines += aliases.map { "\(propertyName(for: $0.alias)): var(\(propertyName(for: $0.base)));" }
        return lines.joined(separator: "\n")
    }

    /// A complete stylesheet: light on `:root`, dark and the two high-contrast sets under media queries.
    public static func stylesheet() -> String {
        func block(_ query: String?, _ variant: Variant) -> String {
            let body = variables(for: variant)
            guard let query else { return ":root {\n\(body)\n}" }
            return "@media \(query) {\n:root {\n\(body)\n}\n}"
        }
        return [
            block(nil, .light),
            block("(prefers-color-scheme: dark)", .dark),
            block("(prefers-contrast: more)", .lightHighContrast),
            block("(prefers-color-scheme: dark) and (prefers-contrast: more)", .darkHighContrast),
        ].joined(separator: "\n")
    }

    /// `RRGGBB` becomes `#RRGGBB`; `RRGGBB@alpha%` becomes `rgba(r, g, b, a)`.
    static func cssColor(_ value: String) -> String {
        guard let color = DSColorTable.parse(value) else { return "#" + value }
        guard color.alpha < 1 else { return "#" + value.prefix(6) }
        return "rgba(\(color.red), \(color.green), \(color.blue), \(color.alpha))"
    }
}

public extension DSColorTable.Row {
    func value(for variant: DSCSS.Variant) -> String {
        switch variant {
        case .light: light
        case .dark: dark
        case .lightHighContrast: highContrastLight
        case .darkHighContrast: highContrastDark
        }
    }
}

public extension DSColorTable {
    struct RGBA: Sendable, Equatable {
        public let red: Int
        public let green: Int
        public let blue: Int
        public let alpha: Double
    }

    /// Parses `RRGGBB` or `RRGGBB@alpha%`.
    static func parse(_ value: String) -> RGBA? {
        let parts = value.split(separator: "@", maxSplits: 1)
        guard let hex = parts.first, hex.count == 6, let n = Int(hex, radix: 16) else { return nil }
        let alpha = parts.count > 1 ? (Double(parts[1]) ?? 100) / 100 : 1
        return RGBA(red: n >> 16 & 0xFF, green: n >> 8 & 0xFF, blue: n & 0xFF, alpha: alpha)
    }
}
