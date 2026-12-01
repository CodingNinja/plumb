import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@Suite("LensCatalog")
struct LensCatalogTests {
    /// The keys of the compiled Lenses table (Swift Build ships `en.lproj/Lenses.strings` and, with plurals,
    /// `Lenses.stringsdict`; decisions/m7a2-01-shell-swiftbuild.md). Fails when neither is in the bundle.
    private func catalogKeys() throws -> Set<String> {
        let tables = ["strings", "stringsdict"].compactMap { ext in
            Bundle.module.url(forResource: "Lenses", withExtension: ext, subdirectory: nil, localization: "en")
        }
        try #require(!tables.isEmpty, "Lenses.strings / Lenses.stringsdict missing from the test bundle")
        var keys = Set<String>()
        for url in tables {
            let table = try #require(NSDictionary(contentsOf: url) as? [String: Any], "\(url.lastPathComponent) is not a table")
            keys.formUnion(table.keys)
        }
        try #require(!keys.isEmpty, "the compiled Lenses table has no keys")
        return keys
    }

    private func modified(_ lens: LensDefinition, home: [HomeModule]? = nil, order: [SidebarDestination]? = nil, hidden: [SidebarDestination]? = nil,
                          terminology: [String: String]? = nil) -> LensDefinition {
        LensDefinition(id: lens.id, titleKey: lens.titleKey, home: home ?? lens.home, sidebarOrder: order ?? lens.sidebarOrder,
                       hiddenSidebarItems: hidden ?? lens.hiddenSidebarItems, defaultFilters: lens.defaultFilters, detailLevel: lens.detailLevel,
                       terminology: terminology ?? lens.terminology, audience: lens.audience, notificationProfile: lens.notificationProfile)
    }

    @Test func buildLoadsFromJSONAndValidates() throws {
        let loaded = try LensCatalog.load(resource: "build", bundle: Bundle.module)
        #expect(loaded == LensCatalog.compiledBuild)
        let keys = try catalogKeys()
        try LensCatalog.validate(loaded) { keys.contains($0) }
        #expect(LensCatalog.build.id == "build")
        #expect(LensCatalog.build.detailLevel == .full)
        #expect(LensCatalog.build.defaultFilters.showSessionNotes && LensCatalog.build.defaultFilters.showAgentFiles)
    }

    @Test func buildSidebarOrderPutsTheFourFirst() {
        let order = LensCatalog.build.sidebarOrder
        #expect(Array(order.prefix(4)) == [.today, .agentContext, .documents, .findings(nil)])
        #expect(Set(order) == Set(SidebarDestination.rows))
        #expect(order.count == 9)
    }

    @Test func jsonRoundTrips() throws {
        let data = try JSONEncoder().encode(LensCatalog.compiledBuild)
        #expect(try JSONDecoder().decode(LensDefinition.self, from: data) == LensCatalog.compiledBuild)
    }

    @Test func missingAntiHidingModuleIsInvalid() {
        let build = LensCatalog.compiledBuild
        #expect(throws: LensValidationError.missingHomeModule(.criticalAndHighFindings)) {
            try LensCatalog.validate(modified(build, home: [.today, .contestedSourcesOfTruth])) { _ in true }
        }
        #expect(throws: LensValidationError.missingHomeModule(.contestedSourcesOfTruth)) {
            try LensCatalog.validate(modified(build, home: [.today, .criticalAndHighFindings])) { _ in true }
        }
    }

    @Test func sidebarOrderMustBeTheNineRowsMinusHidden() {
        let build = LensCatalog.compiledBuild
        #expect(throws: LensValidationError.sidebarOrderMismatch) {
            try LensCatalog.validate(modified(build, order: Array(build.sidebarOrder.dropLast()))) { _ in true }
        }
        #expect(throws: LensValidationError.sidebarOrderMismatch) {
            try LensCatalog.validate(modified(build, order: build.sidebarOrder + [.today])) { _ in true }
        }
        #expect(throws: Never.self) {
            try LensCatalog.validate(modified(build, order: Array(build.sidebarOrder.dropLast()), hidden: [.agents])) { _ in true }
        }
    }

    @Test func unknownTerminologyKeyIsInvalid() throws {
        let keys = try catalogKeys()
        let bad = modified(LensCatalog.compiledBuild, terminology: ["findings": "lens.build.term.nope"])
        #expect(throws: LensValidationError.unknownTerminologyKey(term: "findings", key: "lens.build.term.nope")) {
            try LensCatalog.validate(bad) { keys.contains($0) }
        }
    }

    @Test func termResolvesFromTheCatalog() throws {
        try #require(ShellText.isCompiled(table: "Lenses"))
        #expect(LensCatalog.catalogHasKey("lens.build.term.findings"))
        #expect(!LensCatalog.catalogHasKey("lens.build.term.nope"))
        let word = try #require(LensCatalog.build.term("findings"))
        #expect(String(localized: word) == "Findings")
        #expect(LensCatalog.build.term("unknown") == nil)
        #expect(String(localized: LensCatalog.build.title) == "Build")
    }

    @Test func noLensCanDropACriticalOrHighItem() {
        let kinds = TodayItemKind.allKnown
        let severities: [Severity?] = [nil] + Severity.allKnown
        let hostile = LensDefinition(id: "x", titleKey: "k", home: [], sidebarOrder: [], hiddenSidebarItems: [],
                                     defaultFilters: LensDocumentFilters(showSessionNotes: false, showAgentFiles: false), detailLevel: .low, terminology: [:],
                                     audience: .newcomer, notificationProfile: .quiet)
        for lens in [LensCatalog.build, hostile] {
            for kind in kinds {
                for severity in [Severity.critical, .high] {
                    #expect(lens.showsInToday(kind: kind, severity: severity))
                }
                for severity in severities {
                    if kind == .conflict || kind == .instructionConflict {
                        #expect(lens.showsInToday(kind: kind, severity: severity))
                    }
                }
            }
        }
        #expect(!hostile.showsInToday(kind: .sessionReceipt, severity: .low))
        #expect(LensCatalog.build.showsInToday(kind: .sessionReceipt, severity: nil))
    }
}

private final class BundleToken {}
