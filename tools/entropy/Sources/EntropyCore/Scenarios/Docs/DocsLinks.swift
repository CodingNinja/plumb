import Foundation

extension DocsScenarios {
    /// Exactly four broken links in the guides: a missing file, a missing anchor, a case mismatch and a link to a
    /// renamed document. Every other link in the generated docs resolves.
    static func brokenLinks(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let position = Position.fraction(7, of: 20)

        // docs/hardware-matrix.md is renamed (a real git rename) before the old link in the operator guide is noticed.
        repo.write("docs/hardware-matrix.md", """
        # Hardware matrix

        | Controller | Revision | Supported |
        | --- | --- | --- |
        | Binnacle | B2 | yes |
        | Binnacle | B3 | yes |
        | Helm | A1 | no |
        """ + "\n", at: .fraction(1, of: 10))
        repo.rename("docs/hardware-matrix.md", to: "docs/hardware-support.md",
                    content: Data("""
                    # Hardware matrix

                    | Controller | Revision | Supported |
                    | --- | --- | --- |
                    | Binnacle | B2 | yes |
                    | Binnacle | B3 | yes |
                    | Helm | A1 | no |

                    Revision A1 of the helm is not supported by the current firmware.
                    """.utf8) + Data("\n".utf8),
                    at: .fraction(9, of: 20))

        DocsCommon.append(repo, "docs/flashing.md",
                          "\nThe bench layout is in the [bench rig layout](can-gatewy.md) document.\n", at: position)
        DocsCommon.append(repo, "docs/telemetry-pipeline.md",
                          "\nThe stage budgets follow the [sampling rates](can-gateway.md#sampling-rates).\n", at: position)
        DocsCommon.append(repo, "docs/release-process.md",
                          "\nBefore a release, check the [live panels](Dashboard.md) on the bench.\n", at: position)
        DocsCommon.append(repo, "docs/operator-guide.md",
                          "\nCheck the controller revision in the [hardware matrix](hardware-matrix.md).\n", at: position)

        let findings: [(rule: String, path: String, needle: String, severity: Severity, kind: String, target: String, suggestion: String)] = [
            (DocsCommon.Rule.brokenLink, "docs/flashing.md", "(can-gatewy.md)", .medium, "missing_file",
             "can-gatewy.md", "can-gateway.md"),
            (DocsCommon.Rule.brokenAnchor, "docs/telemetry-pipeline.md", "(can-gateway.md#sampling-rates)", .low,
             "missing_anchor", "can-gateway.md#sampling-rates", "can-gateway.md#sampling-rate"),
            (DocsCommon.Rule.caseMismatch, "docs/release-process.md", "(Dashboard.md)", .medium, "case_mismatch",
             "Dashboard.md", "dashboard.md"),
            (DocsCommon.Rule.linkToRenamed, "docs/operator-guide.md", "(hardware-matrix.md)", .medium,
             "renamed_to", "hardware-matrix.md", "hardware-support.md"),
        ]
        for finding in findings {
            try context.expect(
                rule: finding.rule, path: finding.path, line: .needle(finding.needle), severity: finding.severity,
                basis: .observed,
                details: ["resolution": .string(finding.kind), "target": .string(finding.target),
                          "suggestion": .string(finding.suggestion)]
            )
        }
    }

    /// Code that a later commit deletes, and the docs that still mention it.
    static func deletedReferences(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let created = Position.fraction(1, of: 10)
        let deleted = Position.fraction(11, of: 20)

        repo.write("src/gateway/engine_gateway.cpp", """
        // Engine gateway: forwards accepted frames to the pipeline.
        #include "gateway.h"

        void engine_gateway_forward(const Frame &frame) { pipeline_push(frame); }
        """ + "\n", at: created)
        repo.delete("src/gateway/engine_gateway.cpp", at: deleted)

        repo.write("src/can/packet_codec.cpp", """
        // Packet codec for the vehicle CAN bus.
        #include "packet.h"

        Packet parse_packet_v1(const Frame &frame) { return decode_legacy(frame); }

        Packet parse_packet(const Frame &frame) { return decode(frame); }
        """ + "\n", at: created)
        repo.modify("src/can/packet_codec.cpp", at: deleted) { _ in
            Data("""
            // Packet codec for the vehicle CAN bus.
            #include "packet.h"

            Packet parse_packet(const Frame &frame) { return decode(frame); }
            """.utf8) + Data("\n".utf8)
        }

        repo.write("scripts/flash.sh", data: Data("""
        #!/bin/sh
        # Flash a firmware image onto the controller.
        exec flashtool --image "$1"
        """.utf8) + Data("\n".utf8), mode: .executable, at: created)
        repo.delete("scripts/flash.sh", at: deleted)

        DocsCommon.append(repo, "docs/can-gateway.md",
                          "\nFrames are decoded with parse_packet_v1() before they are filtered.\n",
                          at: .fraction(1, of: 4))
        DocsCommon.append(repo, "docs/flashing.md",
                          "\nStart a flash with scripts/flash.sh and the image path.\n", at: .fraction(1, of: 4))

        // The architecture documents (written by architectureFamily) mention deleted code too: high severity.
        let expected: [(path: String, needle: String, severity: Severity, kind: String, target: String)] = [
            ("docs/architecture.md", "engine_gateway.cpp", .high, "missing_file", "src/gateway/engine_gateway.cpp"),
            ("docs/architecture-new.md", "parse_packet_v1()", .high, "missing_symbol", "parse_packet_v1"),
            ("docs/can-gateway.md", "parse_packet_v1()", .medium, "missing_symbol", "parse_packet_v1"),
            ("docs/flashing.md", "scripts/flash.sh", .medium, "missing_file", "scripts/flash.sh"),
        ]
        for item in expected {
            try context.expect(rule: DocsCommon.Rule.missingReference, path: item.path, line: .needle(item.needle),
                               severity: item.severity, basis: .observed,
                               details: ["resolution": .string(item.kind), "target": .string(item.target)])
        }
    }
}
