import Foundation
import OSLog

/// Why a lens definition is invalid.
public enum LensValidationError: Error, Equatable, Sendable {
    case missingHomeModule(HomeModule)
    case sidebarOrderMismatch
    case unknownTerminologyKey(term: String, key: String)
    case unknownTitleKey(String)
}

/// The shipped lenses and their validation (APP_DESIGN §4.3, §8.6). Only Build ships in M7a; Learn is M13 #5.
public enum LensCatalog {
    /// The String Catalog table that holds lens names and terminology.
    static let table = "Lenses"

    /// The modules every lens home must include (anti-hiding rule).
    public static let requiredHomeModules: [HomeModule] = [.criticalAndHighFindings, .contestedSourcesOfTruth]

    private static let log = Logger(subsystem: "app.plumb.shell", category: "lenses")

    /// The Build lens: loaded from `Resources/Lenses/build.json` and validated; if that fails, the error is logged
    /// and the compiled definition is used.
    public static let build: LensDefinition = {
        do {
            let lens = try load(resource: "build", bundle: Bundle.module)
            try validate(lens)
            return lens
        } catch {
            log.error("Build lens invalid, using the compiled definition: \(String(describing: error), privacy: .public)")
            return compiledBuild
        }
    }()

    /// The lens with `id`; Build for an id that ships no lens yet (Learn is M13).
    public static func lens(id: String) -> LensDefinition {
        build
    }

    /// The Build lens as code, the fallback when the JSON is missing or invalid. Same content as build.json.
    static let compiledBuild = LensDefinition(
        id: "build",
        titleKey: "lens.build.title",
        home: [.today, .criticalAndHighFindings, .contestedSourcesOfTruth],
        sidebarOrder: [.today, .agentContext, .documents, .findings(nil), .systems, .decisions, .ideas, .timeline, .agents],
        hiddenSidebarItems: [],
        defaultFilters: LensDocumentFilters(showSessionNotes: true, showAgentFiles: true),
        detailLevel: .full,
        terminology: ["findings": "lens.build.term.findings", "today": "lens.build.term.today"],
        audience: .developer,
        notificationProfile: .standard
    )

    /// Decodes `Resources/Lenses/<resource>.json` (the bundle keeps or flattens the folder).
    static func load(resource: String, bundle: Bundle) throws -> LensDefinition {
        guard let url = bundle.url(forResource: resource, withExtension: "json", subdirectory: "Lenses")
            ?? bundle.url(forResource: resource, withExtension: "json")
        else { throw CocoaError(.fileNoSuchFile) }
        return try JSONDecoder().decode(LensDefinition.self, from: Data(contentsOf: url))
    }

    /// Throws the first rule `lens` breaks. `keyExists` answers whether a key is in Lenses.xcstrings.
    public static func validate(_ lens: LensDefinition, keyExists: (String) -> Bool = catalogHasKey) throws {
        for module in requiredHomeModules where !lens.home.contains(module) {
            throw LensValidationError.missingHomeModule(module)
        }
        let expected = SidebarDestination.rows.filter { !lens.hiddenSidebarItems.contains($0) }
        guard lens.sidebarOrder.count == expected.count, Set(lens.sidebarOrder) == Set(expected) else {
            throw LensValidationError.sidebarOrderMismatch
        }
        guard keyExists(lens.titleKey) else { throw LensValidationError.unknownTitleKey(lens.titleKey) }
        for (term, key) in lens.terminology.sorted(by: { $0.key < $1.key }) where !keyExists(key) {
            throw LensValidationError.unknownTerminologyKey(term: term, key: key)
        }
    }

    /// True when `key` is in the compiled Lenses catalog.
    public static func catalogHasKey(_ key: String) -> Bool {
        let missing = "\u{0}missing"
        return Bundle.module.localizedString(forKey: key, value: missing, table: table) != missing
    }
}
