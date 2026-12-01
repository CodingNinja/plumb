import AppKit
import Foundation
@testable import PlumbDesign
import SwiftUI
import Testing

/// Aliases, platform colours, strokes, elevation, motion, CSS export, symbols and metrics.
@Suite("Design tokens")
@MainActor
struct TokenTests {
    // MARK: Colours

    @Test func everyTableRowHasAnAssetThatResolvesToTheTableValue() throws {
        // Light and dark through the real catalog. (High-contrast variants are checked in the catalog JSON below,
        // because macOS 26 resolves the high-contrast appearance like aqua; see decisions/m6b-01-snapshot-policy.md.)
        for row in DSColorTable.rows {
            let color = try #require(NSColor(named: "DS/\(row.token)", bundle: .module), "missing asset \(row.token)")
            for (name, hex) in [(NSAppearance.Name.aqua, row.light), (.darkAqua, row.dark)] {
                let resolved = try resolve(color, name)
                let expected = try #require(DSColorTable.parse(hex))
                #expect(abs(resolved.r - Double(expected.red)) <= 1 && abs(resolved.g - Double(expected.green)) <= 1 && abs(resolved.b - Double(expected.blue)) <= 1 && abs(resolved.a - expected.alpha) <= 0.01,
                        "\(row.token) \(name.rawValue)")
            }
        }
    }

    /// The source catalog (the compiled one has no readable JSON): every token the table gives a high-contrast value has
    /// both high-contrast entries, and they carry the table's hex.
    @Test func highContrastVariantsAreInTheCatalog() throws {
        let catalog = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().appending(path: "Sources/PlumbDesign/Resources/DS.xcassets/DS")
        for row in DSColorTable.rows where row.highContrastLight != row.light || row.highContrastDark != row.dark {
            let data = try Data(contentsOf: catalog.appending(path: "\(row.token).colorset/Contents.json"))
            let json = try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
            let colors = try #require(json["colors"] as? [[String: Any]])
            let high = colors.filter { ($0["appearances"] as? [[String: String]])?.contains { $0["appearance"] == "contrast" } ?? false }
            #expect(high.count == 2, "\(row.token) lacks high-contrast entries")
            for entry in high {
                let dark = (entry["appearances"] as? [[String: String]])?.contains { $0["value"] == "dark" } ?? false
                let components = try #require((entry["color"] as? [String: Any])?["components"] as? [String: String])
                let expected = try #require(DSColorTable.parse(dark ? row.highContrastDark : row.highContrastLight))
                #expect(abs((Double(components["red"] ?? "") ?? -1) * 255 - Double(expected.red)) <= 1, "\(row.token) dark=\(dark)")
            }
        }
    }

    @Test func platformColoursResolveFromTheSameAssets() throws {
        let tokens = DSPlatformColor.ds
        let pairs: [(NSColor, String)] = [
            (tokens.bgReader, "bg.reader"), (tokens.labelPrimary, "label.primary"), (tokens.signalAct, "signal.act"),
            (tokens.syntaxKeyword, "syntax.keyword"), (tokens.hypothesis, "hypothesis"), (tokens.freshnessStale, "signal.act"),
            (tokens.severityInfo, "label.tertiary"), (tokens.attested, "label.secondary"),
        ]
        for (color, token) in pairs {
            let row = try #require(DSColorTable.rows.first { $0.token == token })
            let resolved = try resolve(color, .aqua)
            let expected = try #require(DSColorTable.parse(row.light))
            #expect(Int(resolved.r.rounded()) == expected.red && Int(resolved.g.rounded()) == expected.green && Int(resolved.b.rounded()) == expected.blue, "\(token)")
        }
    }

    @Test func aliasesPointAtTheirBaseTokens() throws {
        let c = Color.ds
        #expect(c.freshnessFresh == c.signalOk && c.freshnessDrifting == c.signalWatch && c.freshnessStale == c.signalAct)
        #expect(c.freshnessUnknown == c.labelTertiary && c.signalNeutral == c.labelTertiary && c.severityInfo == c.labelTertiary)
        #expect(c.severityCritical == c.signalUrgent && c.severityHigh == c.signalAct && c.severityMedium == c.signalWatch && c.severityLow == c.signalLow)
        #expect(c.validityDrifted == c.signalWatch && c.validityEvidenceBroken == c.signalAct && c.validitySuspected == c.signalWatch)
        #expect(c.attested == c.labelSecondary)
        // The CSS export carries the same aliases.
        for (alias, base) in DSCSS.aliases {
            #expect(DSCSS.variables(for: .light).contains("\(DSCSS.propertyName(for: alias)): var(\(DSCSS.propertyName(for: base)));"))
        }
    }

    // MARK: Strokes

    @Test func strokeStylesFollowTheBasisGrammar() {
        let observed = DS.Stroke.style(for: .observed)
        #expect(observed.dash.isEmpty && observed.lineWidth == 1)
        let inferred = DS.Stroke.style(for: .inferred)
        #expect(inferred.dash == [1, 2.5] && inferred.lineCap == .round && inferred.lineWidth == 1)
        let hypothesis = DS.Stroke.style(for: .hypothesis)
        #expect(hypothesis.dash == [3, 2] && hypothesis.lineWidth == 1)
        for basis in [DSBasis.observed, .judged, .attested] {
            #expect(DS.Stroke.style(for: basis).dash.isEmpty)
        }
        #expect(DS.Stroke.isBroken(.inferred) && DS.Stroke.isBroken(.hypothesis) && !DS.Stroke.isBroken(.observed))
    }

    @Test func increaseContrastThickensEveryStrokeTo1_5() {
        for basis in DSBasis.allCases {
            #expect(DS.Stroke.style(for: basis, increaseContrast: true).lineWidth == 1.5)
            #expect(DS.Stroke.style(for: basis, increaseContrast: false).lineWidth == 1)
        }
        #expect(DS.Stroke.style(for: .inferred, increaseContrast: true).dash == [1, 2.5])
    }

    @Test func strokeColoursClearThreeToOneOnTheContentSurfaces() throws {
        // The stroke colours are tokens; check them as the §5.11 "strokes" row says, in all four sets.
        let tokens = ["label.secondary", "label.tertiary", "hypothesis", "validity.verified"]
        #expect(try ContrastTests.failures(tokens, on: ["bg.content", "bg.raised", "bg.reader"], atLeast: 3).isEmpty)
    }

    // MARK: Elevation

    @Test func elevationValuesMatchTheSpec() {
        #expect(DS.Elevation.e0.shadow(dark: false) == nil && DS.Elevation.e0.shadow(dark: true) == nil)
        #expect(DS.Elevation.e1.shadow(dark: false) == .init(opacity: 0.06, blur: 3, y: 1))
        #expect(DS.Elevation.e1.shadow(dark: true) == .init(opacity: 0.40, blur: 3, y: 1))
        #expect(DS.Elevation.e2.shadow(dark: false) == .init(opacity: 0.10, blur: 12, y: 4))
        #expect(DS.Elevation.e2.shadow(dark: true) == .init(opacity: 0.50, blur: 12, y: 4))
        #expect(DS.Elevation.e3.shadow(dark: false) == .init(opacity: 0.16, blur: 32, y: 12))
        #expect(DS.Elevation.e3.shadow(dark: true) == .init(opacity: 0.60, blur: 32, y: 12))
    }

    // MARK: Motion

    @Test func reduceMotionResolvesEveryMotionToTheCrossfade() {
        let crossfade = Animation.easeInOut(duration: 0.15)
        let motions: [Animation] = [DS.Motion.instant, DS.Motion.quick, DS.Motion.standard, DS.Motion.gentle, DS.Motion.strata, DS.Motion.ringFill, DS.Motion.glassMorph]
        for motion in motions {
            #expect(DS.Motion.resolved(motion, reduceMotion: true) == crossfade)
            #expect(DS.Motion.resolved(motion, reduceMotion: false) == motion)
        }
        #expect(DS.Motion.reduced == crossfade)
    }

    // MARK: CSS

    @Test func cssVariablesCoverEveryTokenInEveryVariant() throws {
        for variant in DSCSS.Variant.allCases {
            let css = DSCSS.variables(for: variant)
            for row in DSColorTable.rows {
                #expect(css.contains("\(DSCSS.propertyName(for: row.token)): "), "\(row.token) \(variant)")
            }
        }
        let light = DSCSS.variables(for: .light), dark = DSCSS.variables(for: .dark), high = DSCSS.variables(for: .lightHighContrast)
        #expect(light.contains("--ds-bg-window: #F5F5F7;") && dark.contains("--ds-bg-window: #1C1C1E;") && high.contains("--ds-bg-window: #F0F0F2;"))
        #expect(light.contains("--ds-bg-readerArchival: #F7F2E8;") && light.contains("--ds-signal-ok: #0B7D71;"))
        #expect(light.contains("--ds-bg-hover: rgba(0, 0, 0, 0.04);") && dark.contains("--ds-separator: rgba(255, 255, 255, 0.11);"))
        let sheet = DSCSS.stylesheet()
        #expect(sheet.hasPrefix(":root {") && sheet.contains("prefers-color-scheme: dark") && sheet.contains("prefers-contrast: more"))
    }

    // MARK: Symbols (V3)

    @Test func everySymbolNameResolvesOnThisSDK() {
        func check<S: DSSymbolName>(_: S.Type) {
            for symbol in S.allCases {
                #expect(NSImage(systemSymbolName: symbol.name, accessibilityDescription: nil) != nil, "\(S.self).\(symbol) = \(symbol.name)")
            }
        }
        check(DS.Symbol.Sidebar.self); check(DS.Symbol.Intent.self); check(DS.Symbol.Finding.self)
        check(DS.Symbol.FindingState.self); check(DS.Symbol.Lifecycle.self); check(DS.Symbol.IdeaDecision.self)
        check(DS.Symbol.Provenance.self); check(DS.Symbol.Severity.self); check(DS.Symbol.Validity.self)
        check(DS.Symbol.Authority.self); check(DS.Symbol.Freshness.self)
    }

    @Test func verifyNamesUseThePrimaryWhenItExistsAndTheListedFallbackWhenNot() {
        let used = Set(
            DS.Symbol.Intent.allCases.map(\.name) + DS.Symbol.Finding.allCases.map(\.name) + DS.Symbol.Lifecycle.allCases.map(\.name)
                + DS.Symbol.Severity.allCases.map(\.name) + DS.Symbol.Authority.allCases.map(\.name) + DS.Symbol.Sidebar.allCases.map(\.name)
        )
        #expect(DS.Symbol.verified.count == 9)
        for (primary, fallback) in DS.Symbol.verified {
            let exists = NSImage(systemSymbolName: primary, accessibilityDescription: nil) != nil
            if exists {
                #expect(used.contains(primary), "\(primary) exists, so the constants must use it")
            } else {
                let fallback = fallback ?? ""
                #expect(!used.contains(primary) && used.contains(fallback), "\(primary) is missing; fallback \(fallback) must be used")
            }
        }
    }

    @Test func customSymbolsAreNamedButNotSystemSymbols() {
        #expect(DS.Symbol.Custom.linkBroken.rawValue == "ds.link.broken")
        #expect(DS.Symbol.Custom.allCases.count == 6)
    }

    // MARK: Metrics

    @Test func metricsMatchTheSpec() {
        #expect(DS.Metric.listIndent == 22 && DS.Metric.codeBlockPaddingV == 14 && DS.Metric.codeBlockPaddingH == 16)
        #expect(DS.Metric.glyphTileSmall == 20 && DS.Metric.glyphTileLarge == 32)
        #expect(DS.Metric.pillHeight == 18 && DS.Metric.pillHeightCompact == 16 && DS.Metric.evidenceChipHeight == 22)
        #expect(DS.Metric.popoverWidthNarrow == 340 && DS.Metric.popoverWidthWide == 360 && DS.Metric.inspectorKeyColumn == 92)
        #expect(DS.Metric.gutterMarker == 8 && DS.Metric.freshnessDot == 10 && DS.Metric.hitArea == 20)
        #expect(DS.prominentIdentifier == "ds.prominent")
    }
}

/// Resolves a dynamic colour under an appearance to sRGB components (0...255, alpha 0...1).
@MainActor
private func resolve(_ color: NSColor, _ name: NSAppearance.Name) throws -> (r: Double, g: Double, b: Double, a: Double) {
    let appearance = try #require(NSAppearance(named: name))
    var out: NSColor?
    appearance.performAsCurrentDrawingAppearance { out = color.usingColorSpace(.sRGB) }
    let c = try #require(out)
    return (Double(c.redComponent) * 255, Double(c.greenComponent) * 255, Double(c.blueComponent) * 255, Double(c.alphaComponent))
}
