import Foundation
import PlumbClient

/// Where the Systems map gets its picture from: one call, `systems.graph`. The map takes this instead of a whole
/// `ShellBackend` so it needs nothing added to the shared backend contract (Core/ShellBackend.swift): the app's real
/// backend (`PlumbClientShellBackend`) answers it through the same client as every other list, and any other backend
/// (fixtures, tests) simply doesn't, so the map says "can't reach Plumb" rather than drawing something made up.
protocol SystemsGraphProviding: Sendable {
    func systemsGraph(_ params: SystemsGraphParams) async throws -> SystemsGraphResult
}

extension PlumbClientShellBackend: SystemsGraphProviding {
    func systemsGraph(_ params: SystemsGraphParams) async throws -> SystemsGraphResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta, repoID: params.scope.repoID)
        let sent = params
        do {
            return try await client.api.systemsGraph(sent)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}

enum SystemsMapText {
    static let table = "SystemsMap"

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: resource(key))
    }
}
