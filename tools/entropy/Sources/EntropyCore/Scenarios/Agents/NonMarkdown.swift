import Foundation

/// Non-Markdown artefacts: an OpenAPI spec, YAML config, tests named after symbols and a Mermaid diagram.
enum NonMarkdownFiles {
    static let openAPIPath = "api/openapi.yaml"
    static let configPath = "config/telltale.yaml"
    static let apiDocPath = "docs/reference/api.md"
    static let configDocPath = "docs/reference/config-keys.md"
    static let diagramPath = "design/gateway-flow.md"
    static let gatewayPath = "Sources/BLE/Gateway.swift"

    /// (operationId, method, path, documented)
    static let operations: [(id: String, method: String, path: String, documented: Bool)] = [
        ("listTrips", "get", "/trips", true),
        ("createTrip", "post", "/trips", true),
        ("getTrip", "get", "/trips/{id}", true),
        ("exportTrip", "get", "/trips/{id}/export", false),
    ]

    static let openAPI = AgentsKit.text([
        "openapi: 3.0.3",
        "info:",
        "  title: Telltale fleet API",
        "  version: 1.0.0",
        "paths:",
        "  /trips:",
        "    get:",
        "      operationId: listTrips",
        "      summary: List recorded trips",
        "      responses:",
        "        '200':",
        "          description: A page of trips",
        "    post:",
        "      operationId: createTrip",
        "      summary: Upload a recorded trip",
        "      responses:",
        "        '201':",
        "          description: The stored trip",
        "  /trips/{id}:",
        "    get:",
        "      operationId: getTrip",
        "      summary: Fetch one trip",
        "      responses:",
        "        '200':",
        "          description: The trip",
        "  /trips/{id}/export:",
        "    get:",
        "      operationId: exportTrip",
        "      summary: Export one trip as CSV",
        "      responses:",
        "        '200':",
        "          description: The CSV file",
    ])

    static let apiDoc = AgentsKit.text([
        "# Fleet API reference", "",
        "The fleet API is described in `api/openapi.yaml`.", "",
        "- `listTrips` returns a page of recorded trips.",
        "- `createTrip` stores a trip uploaded from a boat.",
        "- `getTrip` returns one trip by its id.",
    ])

    static let configKeys = ["trim.rate_hz", "trim.max_angle", "ble.scan_timeout_ms", "dashboard.refresh_s"]

    static let config = AgentsKit.text([
        "trim:",
        "  rate_hz: 20",
        "  max_angle: 12",
        "ble:",
        "  scan_timeout_ms: 5000",
        "dashboard:",
        "  refresh_s: 5",
    ])

    static let configDoc = AgentsKit.text([
        "# Configuration keys", "",
        "The file `config/telltale.yaml` holds the settings.", "",
        "- `trim.rate_hz` sets how often the trim loop runs.",
        "- `trim.max_angle` sets the largest trim angle.",
        "- `ble.scan_timeout_ms` sets how long a scan for the helm display lasts.",
        "- `dashboard.refresh_s` sets how often the dashboard asks for new readings.",
    ])

    static let gateway = AgentsKit.text([
        "import Foundation", "",
        "/// Relays readings from the boat bus to the phone.",
        "public struct Gateway {",
        "    public var relayInterval: Int", "",
        "    public init(relayInterval: Int = 1) {",
        "        self.relayInterval = relayInterval",
        "    }", "",
        "    public func relay(_ value: Int) -> Int {",
        "        value / max(relayInterval, 1)",
        "    }",
        "}",
    ])

    static let diagram = AgentsKit.text([
        "# Gateway data flow", "",
        "The diagram shows how readings travel from the boat to the helm display.", "",
        "```mermaid",
        "flowchart LR",
        "    Sensors --> Gateway",
        "    Gateway --> TrimGovernor",
        "    Gateway --> LinkSession",
        "    TrimGovernor --> HelmDisplay",
        "```",
    ])

    /// (test file stem, symbol under test, source path)
    static let tests: [(name: String, symbol: String, source: String)] = [
        ("TrimLimitsTests", "TrimLimits", "Sources/EngineTrim/TrimLimits.swift"),
        ("TrimFilterTests", "TrimFilter", "Sources/EngineTrim/TrimFilter.swift"),
        ("TrimActuatorTests", "TrimActuator", "Sources/EngineTrim/TrimActuator.swift"),
    ]

    static func testSource(name: String, symbol: String) -> String {
        AgentsKit.text([
            "import XCTest",
            "@testable import EngineTrim", "",
            "final class \(name): XCTestCase {",
            "    func testClampStaysInsideTheLimit() {",
            "        XCTAssertEqual(\(symbol)().clamp(100), 10)",
            "    }",
            "}",
        ])
    }

    static let readmeLinks = AgentsKit.text([
        "## Reference", "",
        "- [Fleet API reference](\(apiDocPath))",
        "- [Configuration keys](\(configDocPath))",
        "- [Gateway data flow](\(diagramPath))",
    ])
}

extension AgentsScenarios {
    /// OpenAPI (4 operations, 1 undocumented), YAML config keys mentioned in docs, tests named after symbols and a
    /// Mermaid diagram that names Gateway.
    static func nonMarkdown(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        typealias F = NonMarkdownFiles
        repo.commit(at: .slot(30), kit.meta(kit.theo, "Add the OpenAPI spec and its reference page"))
        repo.write(F.openAPIPath, F.openAPI, at: .slot(30))
        repo.write(F.apiDocPath, F.apiDoc, at: .slot(30))
        repo.commit(at: .slot(33), kit.meta(kit.mara, "Add the YAML config and document its keys"))
        repo.write(F.configPath, F.config, at: .slot(33))
        repo.write(F.configDocPath, F.configDoc, at: .slot(33))
        repo.commit(at: .slot(36), kit.meta(kit.priya, "Add the Gateway relay and its data flow diagram"))
        repo.write(F.gatewayPath, F.gateway, at: .slot(36))
        repo.write(F.diagramPath, F.diagram, at: .slot(36))
        repo.fragment(file: "README.md", key: "44-reference", order: 44, text: F.readmeLinks, from: .slot(36))
        repo.commit(at: .slot(135), kit.meta(kit.theo, "Add tests for the trim limits, filter and actuator"))
        for test in F.tests {
            repo.write("Tests/EngineTrimTests/\(test.name).swift", F.testSource(name: test.name, symbol: test.symbol),
                       at: .slot(135))
        }

        context.record {
            for operation in F.operations {
                $0.expectedDocs = ($0.expectedDocs ?? []) + [ExpectedEntry(
                    scenario: "nonMarkdown", repo: "telltale", path: F.openAPIPath, key: "api_op:\(operation.id)",
                    details: kit.object(["kind": .string("api_op"), "method": .string(operation.method),
                                         "route": .string(operation.path),
                                         "documented": .bool(operation.documented),
                                         "doc_path": operation.documented ? .string(F.apiDocPath) : .null]))]
            }
            for key in F.configKeys {
                $0.expectedDocs = ($0.expectedDocs ?? []) + [ExpectedEntry(
                    scenario: "nonMarkdown", repo: "telltale", path: F.configPath, key: "config_key:\(key)",
                    details: kit.object(["kind": .string("config_key"), "doc_path": .string(F.configDocPath)]))]
            }
            for test in F.tests {
                $0.expectedDocs = ($0.expectedDocs ?? []) + [ExpectedEntry(
                    scenario: "nonMarkdown", repo: "telltale", path: "Tests/EngineTrimTests/\(test.name).swift",
                    key: "tests:\(test.symbol)",
                    details: kit.object(["kind": .string("tests_edge"), "symbol": .string(test.symbol),
                                         "symbol_path": .string(test.source)]))]
            }
            for node in ["Gateway", "TrimGovernor", "LinkSession", "HelmDisplay"] {
                $0.expectedDocs = ($0.expectedDocs ?? []) + [ExpectedEntry(
                    scenario: "nonMarkdown", repo: "telltale", path: F.diagramPath, key: "diagram_mention:\(node)",
                    details: kit.object(["kind": .string("diagram_mention"), "node": .string(node)]))]
            }
        }
    }
}
