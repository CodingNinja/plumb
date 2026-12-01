import Foundation

extension DocsScenarios {
    /// `docs/architecture.md`, `-new`, `-final`, `-final-v2`: one version family. v2 is the newest and the most
    /// linked (README plus the six guides); two of the older ones mention code that a later commit deletes.
    static func architectureFamily(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name
        let family = [
            "docs/architecture.md", "docs/architecture-new.md", "docs/architecture-final.md",
            "docs/architecture-final-v2.md",
        ]

        // The guides exist from here on; later scenarios append their own sections.
        for name in DocsCommon.guides {
            repo.write(DocsCommon.guidePath(name), (DocsCommon.guideIntro[name] ?? "") + "\n", at: DocsCommon.guideBase)
        }

        repo.write("docs/architecture.md", """
        # Architecture

        The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard.

        ## Gateway

        The gateway runs in `src/gateway/engine_gateway.cpp` and forwards every accepted frame to the pipeline.

        ## Pipeline

        The pipeline decodes frames and stores them for the dashboard.
        """ + "\n", at: .fraction(1, of: 8))

        repo.write("docs/architecture-new.md", """
        # Architecture

        The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This revision
        replaces [the first draft](architecture.md).

        ## Gateway

        The gateway decodes raw frames with parse_packet_v1() before it forwards them.

        ## Pipeline

        The pipeline keeps one queue per stage and stores decoded frames for the dashboard.
        """ + "\n", at: .fraction(1, of: 4))

        repo.write("docs/architecture-final.md", """
        # Architecture

        The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This is the final
        revision after the review; it supersedes [the new draft](architecture-new.md).

        ## Gateway

        The gateway forwards accepted frames to the pipeline through a bounded ring.

        ## Pipeline

        The pipeline keeps one queue per stage and stores decoded frames for the dashboard.
        """ + "\n", at: .fraction(2, of: 5))

        repo.write("docs/architecture-final-v2.md", """
        # Architecture

        The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This version
        supersedes [the final revision](architecture-final.md) and describes the code as it is today.

        ## Gateway

        The gateway forwards accepted frames to the pipeline through a bounded ring and reports link health to the
        operator guide.

        ## Pipeline

        The pipeline keeps one queue per stage, stores decoded frames for the dashboard and exposes replay.
        """ + "\n", at: .fraction(3, of: 5))

        // Each guide links the newest version once the newest version exists.
        for name in DocsCommon.guides {
            DocsCommon.append(repo, DocsCommon.guidePath(name),
                              "\nFor the big picture see the [architecture overview](architecture-final-v2.md).\n",
                              at: .fraction(13, of: 20))
        }

        // v2 is linked from the README fragment (planned by manifestFacts' links fragment) and the six guides.
        let inbound = DocsCommon.guides.count + 1
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "architectureFamily", repo: repoName, kind: "version_family", members: family,
                canonical: "docs/architecture-final-v2.md",
                details: ["stem": .string("architecture"), "newest": .string("docs/architecture-final-v2.md"),
                          "inbound_links_of_winner": .int(Int64(inbound))]
            ))
        }
        DocsCommon.expectDoc(context, repo: repoName, path: "docs/architecture-final-v2.md", [
            "authority_label": .string("source_of_truth"), "basis": .string("inferred"),
            "inbound_doc_links": .int(Int64(inbound)),
        ])
        for loser in family.dropLast() {
            DocsCommon.expectDoc(context, repo: repoName, path: loser, [
                "authority_label": .string("superseded_candidate"), "basis": .string("inferred"),
                "supersession": .string("structural"),
            ])
        }
    }
}
