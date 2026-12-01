import AppKit
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// qa-05 (design/quality-audit.md DS-*, X-02..X-04): what a person would notice about the shared components.
@Suite("qa-05: design system")
@MainActor
struct QA05DesignSystemTests {
    // MARK: DS-05 / ENG-08: the accent follows the user's accent colour

    @Test func accentFollowsTheSystemAccent() {
        #expect(Color.ds.accent == Color.accentColor)
        #expect(DSPlatformColor.ds.accent == NSColor.controlAccentColor)
        // The brand indigo stays available (CSS export, art) and still comes from the catalog.
        var brand: NSColor?
        NSAppearance(named: .aqua)?.performAsCurrentDrawingAppearance { brand = DSPlatformColor.ds.accentBrand.usingColorSpace(.sRGB) }
        #expect(brand.map { Int(($0.redComponent * 255).rounded()) } == 0x4A)
    }

    // MARK: DS-08: a missing colour never crashes

    @Test func missingColourFallsBackToTheTable() throws {
        let color = DSColorTable.fallbackColor("DS/signal.act")
        var resolved: NSColor?
        NSAppearance(named: .aqua)?.performAsCurrentDrawingAppearance {
            resolved = color.usingColorSpace(.sRGB)
        }
        let rgb = try #require(resolved)
        #expect(Int((rgb.redComponent * 255).rounded()) == 0xB8)
        var dark: NSColor?
        NSAppearance(named: .darkAqua)?.performAsCurrentDrawingAppearance { dark = color.usingColorSpace(.sRGB) }
        #expect(dark.map { Int(($0.redComponent * 255).rounded()) } == 0xFF)
        // An unknown token is a visible magenta, not a crash.
        let unknown = DSColorTable.fallbackColor("DS/no.such.token").usingColorSpace(.sRGB)
        #expect(unknown?.greenComponent == 0)
    }

    // MARK: DS-13: contrast with margin

    @Test func tertiaryAndActSignalHaveMargin() throws {
        func ratio(_ fg: String, _ bg: String, _ variant: DSCSS.Variant) throws -> Double {
            let f = try #require(DSColorTable.rows.first { $0.token == fg }.flatMap { DSColorTable.parse($0.value(for: variant)) })
            let b = try #require(DSColorTable.rows.first { $0.token == bg }.flatMap { DSColorTable.parse($0.value(for: variant)) })
            return ContrastTests.ratio(f, b)
        }
        for variant in DSCSS.Variant.allCases {
            #expect(try ratio("label.tertiary", "bg.content", variant) >= 5, "tertiary \(variant)")
            #expect(try ratio("label.tertiary", "bg.sunken", variant) >= 4.5, "tertiary on sunken \(variant)")
            #expect(try ratio("signal.act", "bg.sunken", variant) >= 4.5, "act on sunken \(variant)")
        }
        // Increase Contrast now has its own quaternary and hypothesis values.
        for token in ["label.quaternary", "hypothesis"] {
            let row = try #require(DSColorTable.rows.first { $0.token == token })
            #expect(row.highContrastLight != row.light && row.highContrastDark != row.dark, "\(token)")
        }
    }

    // MARK: DS-04: secondary text on a selected row

    @Test func labelStylesFollowTheSelectedRow() {
        var plain = EnvironmentValues()
        plain.backgroundProminence = .standard
        var selected = EnvironmentValues()
        selected.backgroundProminence = .increased
        for level in [DSLabelStyle.Level.secondary, .tertiary, .quaternary] {
            let normal = String(describing: DSLabelStyle(level).resolve(in: plain))
            let onAccent = String(describing: DSLabelStyle(level).resolve(in: selected))
            #expect(normal != onAccent, "\(level) must change on a selected row")
            #expect(onAccent.localizedCaseInsensitiveContains("hierarchical") || onAccent.contains("\(level)"), "\(onAccent)")
        }
    }

    // MARK: DS-06 / X-04: text follows the text size

    private func height(of font: Font, size: DynamicTypeSize) -> CGFloat {
        let renderer = ImageRenderer(content: Text(verbatim: "Plumb").font(font).fixedSize().environment(\.dynamicTypeSize, size))
        return renderer.nsImage?.size.height ?? 0
    }

    @Test func typeTokensAreTextStyles() {
        // Same size as the spec at the default text size, built on the text style (so they scale where SwiftUI does).
        #expect(Font.ds.body == Font.system(.body))
        #expect(Font.ds.callout == Font.system(.callout))
        #expect(Font.ds.caption == Font.system(.subheadline))
        #expect(Font.ds.badge == Font.system(.subheadline, weight: .semibold))
        #expect(DSTextStyle.allCases.allSatisfy { $0.pointSize >= 11 }, "11 pt floor")
    }

    @Test func typeTokensGrowWithTextSize() {
        // Measured 2026-11-28 on macOS 26: SwiftUI text styles and @ScaledMetric do not change with
        // `dynamicTypeSize` on the Mac (they do on iOS), so the app needs its own text-size setting (Not done).
        withKnownIssue("macOS SwiftUI ignores dynamicTypeSize for text styles", isIntermittent: true) {
            for (name, font) in [("body", Font.ds.body), ("caption", Font.ds.caption), ("badge", Font.ds.badge)] {
                let normal = height(of: font, size: .large), big = height(of: font, size: .xxxLarge)
                #expect(big > normal, "\(name): \(normal) -> \(big)")
            }
        }
    }

    @Test func pillIsAtLeast18PointsHigh() {
        let height = ImageRenderer(content: DSPill("Source of truth").fixedSize()).nsImage?.size.height ?? 0
        #expect(height >= 18)
    }

    // MARK: X-02 / DS-02 / DS-01: VoiceOver roles

    @Test func everyRoleHasATrait() {
        #expect(DSA11yRole.image.traits == .isImage)
        #expect(DSA11yRole.text.traits == .isStaticText)
        #expect(DSA11yRole.header.traits == .isHeader)
    }

    // MARK: DS-03, DS-10, DS-16: words

    @Test func plainWordsAndPlurals() {
        #expect(InspectorSection<EmptyView, EmptyView>.countValue(1) == "1 item")
        #expect(InspectorSection<EmptyView, EmptyView>.countValue(3) == "3 items")
        #expect(BasisText.explanation(.observed) == "Seen in your files or git history")
        #expect(BasisText.explanation(.judged) == "You decided this")
        for basis in DSBasis.allCases {
            let words = BasisText.explanation(basis).lowercased()
            for jargon in ["deterministic", "ledger", "heuristic", "asserted"] { #expect(!words.contains(jargon), "\(basis): \(words)") }
        }
        #expect(!BasisText.hypothesisHelp(model: "m", promptVersion: 3, date: .now).contains("prompt v"))
        #expect(PanelText.string("why.title", "What changed") == "What changed")
    }

    // MARK: Renders (quality-bar §8): light and dark of the shared components

    private var board: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            Text(verbatim: "Basis marks, pills and badges").font(Font.ds.sectionLabel).foregroundStyle(.dsSecondary)
            HStack(spacing: DS.Space.m) {
                ForEach(DSBasis.allCases, id: \.self) { DSBasisMark($0, showsLabel: true) }
            }
            HStack(spacing: DS.Space.s) {
                DSPill("Outline", symbol: DS.Symbol.Provenance.branch, variant: .outline)
                DSPill("Filled", variant: .filled, tint: Color.ds.accentBrand)
                DSPill("Compact", variant: .dashed, compact: true)
                DSHypothesisMark(model: "apple-fm-3b", promptVersion: 2, date: DSSnapshotEnvironment.now)
            }
            Text(verbatim: "Selected row: secondary text follows the selection").font(Font.ds.sectionLabel).foregroundStyle(.dsSecondary)
            List(selection: .constant(Set([1]))) {
                ForEach(1 ... 2, id: \.self) { i in
                    VStack(alignment: .leading) {
                        Text(verbatim: "Row \(i)").font(Font.ds.body)
                        Text(verbatim: "Secondary detail").font(Font.ds.caption).foregroundStyle(.dsSecondary)
                        Text(verbatim: "Tertiary detail").font(Font.ds.caption).foregroundStyle(.dsTertiary)
                    }
                    .tag(i)
                }
            }
            .frame(height: 110)
            InspectorSection("Findings", count: 1) { InspectorRow("Health", "Drifting") }
            EmptyState(
                symbol: DS.Symbol.Sidebar.findings,
                title: "Nothing needs you",
                message: "Every document Plumb checked matches your code. New findings appear here as soon as they're found.",
                action: EmptyStateAction("Check Again") {}
            )
            .frame(height: 240)
        }
        .padding(DS.Space.xl)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color.ds.bgContent)
    }

    @Test func renderSharedComponents() {
        assertDSSnapshot(of: board, named: "qa05-shared-components", size: CGSize(width: 640, height: 640), modes: [.light, .dark])
    }
}
