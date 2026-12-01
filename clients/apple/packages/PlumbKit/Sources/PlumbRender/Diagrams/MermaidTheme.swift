import Foundation
import PlumbDesign

/// The Mermaid theme of one design-system colour set: `theme: base` with every variable taken from the token table
/// (APP_DESIGN §5.3.2: "theme from tokens"), so a diagram in the dark well is drawn from the dark tokens and a token
/// change changes the cache key.
public struct MermaidTheme: Sendable, Equatable {
    public var variant: DSCSS.Variant
    /// Mermaid `themeVariables`, name to CSS colour or font.
    public var variables: [String: String]

    public var isDark: Bool { variant == .dark || variant == .darkHighContrast }

    /// A short stable name of the colour set, for logs and tests.
    public var name: String {
        switch variant {
        case .light: "light"
        case .dark: "dark"
        case .lightHighContrast: "light-high-contrast"
        case .darkHighContrast: "dark-high-contrast"
        }
    }

    /// The diagram text size at the default reader size; it grows and shrinks with the reader's text size (ENG-16).
    public static let defaultFontSize: CGFloat = 14

    /// The diagram text size for a reader whose body text is `baseSize` points: in step with the reader, in half points.
    public static func fontSize(forReaderBaseSize baseSize: CGFloat) -> CGFloat {
        ((defaultFontSize * baseSize / RenderContext.defaultBaseSize) * 2).rounded() / 2
    }

    /// The colour set for an appearance, the high-contrast one when Increase Contrast is on (ENG-13).
    public static func variant(dark: Bool, increaseContrast: Bool) -> DSCSS.Variant {
        switch (dark, increaseContrast) {
        case (false, false): .light
        case (true, false): .dark
        case (false, true): .lightHighContrast
        case (true, true): .darkHighContrast
        }
    }

    public var fontSize: CGFloat

    public init(variant: DSCSS.Variant, fontSize: CGFloat = MermaidTheme.defaultFontSize) {
        self.variant = variant
        self.fontSize = fontSize
        func color(_ token: String) -> String {
            guard let row = DSColorTable.rows.first(where: { $0.token == token }) else {
                preconditionFailure("MermaidTheme uses the unknown colour token \(token)")
            }
            return Self.solid(row.value(for: variant))
        }
        let ink = color("label.primary")
        let line = color("label.secondary")
        let border = color("separator.strong")
        let node = color("bg.raised")
        let well = color("bg.sunken")
        let panel = color("bg.window")
        variables = [
            "darkMode": (variant == .dark || variant == .darkHighContrast) ? "true" : "false",
            "background": well,
            "fontFamily": "-apple-system, BlinkMacSystemFont, 'SF Pro Text', system-ui, sans-serif",
            "fontSize": String(format: "%gpx", Double(fontSize)),
            "primaryColor": node,
            "primaryTextColor": ink,
            "primaryBorderColor": border,
            "secondaryColor": panel,
            "secondaryTextColor": ink,
            "secondaryBorderColor": border,
            "tertiaryColor": color("bg.content"),
            "tertiaryTextColor": ink,
            "tertiaryBorderColor": border,
            "lineColor": line,
            "textColor": ink,
            "mainBkg": node,
            "nodeBorder": border,
            "nodeTextColor": ink,
            "clusterBkg": panel,
            "clusterBorder": border,
            "titleColor": ink,
            "edgeLabelBackground": well,
            "noteBkgColor": color("bg.content"),
            "noteTextColor": ink,
            "noteBorderColor": border,
            "actorBkg": node,
            "actorBorder": border,
            "actorTextColor": ink,
            "actorLineColor": line,
            "signalColor": line,
            "signalTextColor": ink,
            "labelBoxBkgColor": node,
            "labelBoxBorderColor": border,
            "labelTextColor": ink,
            "loopTextColor": ink,
            "activationBkgColor": panel,
            "activationBorderColor": border,
            "sequenceNumberColor": color("bg.raised"),
            "errorBkgColor": color("signal.urgent"),
            "errorTextColor": color("bg.raised"),
        ]
    }

    /// The theme as the renderer's cache-key part: the name and every variable in sorted order, so changing a token
    /// value or this mapping gives a new key.
    public var cacheIdentity: String {
        name + ";" + variables.sorted { $0.key < $1.key }.map { "\($0.key)=\($0.value)" }.joined(separator: ";")
    }

    /// The `config` object passed to `mermaid.initialize` (JSON).
    var configJSON: String {
        let object: [String: Any] = [
            "theme": "base",
            "themeVariables": variables,
            "themeCSS": ".edgeLabel, .edgeLabel p, .edgeLabel span { background-color: var(--ds-bg-sunken); }",
        ]
        guard let data = try? JSONSerialization.data(withJSONObject: object, options: [.sortedKeys]) else {
            preconditionFailure("a theme made of strings is always JSON")
        }
        return String(decoding: data, as: UTF8.self)
    }

    /// `#RRGGBB`: Mermaid's colour maths needs opaque colours, so alpha is dropped (the tokens the theme uses are
    /// all opaque).
    private static func solid(_ value: String) -> String {
        guard let color = DSColorTable.parse(value) else { return "#" + value }
        return String(format: "#%02X%02X%02X", color.red, color.green, color.blue)
    }
}
