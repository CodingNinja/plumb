import Foundation
@testable import PlumbClient
import Testing

/// The reader area of the demo daemon through the real PlumbClient transport (M6a): documents.get, the render tree
/// of READER_ELEMENTS and LONG_DOC read to the end, overlays, claims.get, and Verify with its documents.detail events.
@Suite("Demo reader", .serialized, .timeLimit(.minutes(5)), DemoDaemon.enabled)
struct DemoReaderTests {
    /// The id of the repository named `telltale` in the committed world.
    static func telltaleScope() throws -> Scope {
        struct Row: Decodable { let id: String; let name: String }
        let url = DemoDaemon.demoData.appendingPathComponent("world/repos.json")
        let rows = try JSONDecoder().decode([Row].self, from: Data(contentsOf: url))
        let repo = try #require(rows.first { $0.name == "telltale" })
        return Scope(repoID: repo.id, kind: .default)
    }

    static func detail(_ client: PlumbClient, _ scope: Scope, path: String) async throws -> DocumentDetail {
        try await client.api.documentsGet(DocumentsGetParams(scope: scope, path: path, meta: RequestMeta(repoID: scope.repoID)))
    }

    /// Every block of a page, nested ones included.
    static func allBlocks(_ blocks: [RenderBlock]) -> [RenderBlock] {
        blocks.flatMap { block -> [RenderBlock] in
            let kids: [RenderBlock] = switch block.data {
            case let .blockquote(q): q.children
            case let .list(l): l.items.flatMap(\.children)
            case let .callout(c): c.children
            case let .details(d): d.children
            case let .footnoteDefinition(f): f.children
            default: []
            }
            return [block] + allBlocks(kids)
        }
    }

    /// Reads a document's render tree to the last page; returns the pages, their top-level blocks and the first
    /// page's decode time.
    static func renderAll(_ client: PlumbClient, _ scope: Scope, _ doc: DocumentDetail) async throws -> (pages: [RenderPage], first: Duration) {
        var pages: [RenderPage] = []
        var cursor: String?
        var first = Duration.zero
        repeat {
            let params = DocumentsRenderParams(scope: scope, docUID: doc.docUID, cursor: cursor, meta: RequestMeta(repoID: scope.repoID))
            var page: RenderPage?
            let took = try await ContinuousClock().measure { page = try await client.api.documentsRender(params) }
            let got = try #require(page)
            if pages.isEmpty {
                first = took
            }
            #expect(got.docUID == doc.docUID)
            #expect(got.contentOid == doc.contentOid)
            pages.append(got)
            cursor = got.nextCursor
        } while cursor != nil
        return (pages, first)
    }

    @Test("documents.get decodes the header, the three clocks and the states of READER_ELEMENTS")
    func getDecodes() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start(events: "off")
        let scope = try Self.telltaleScope()
        let doc = try await Self.detail(client, scope, path: "demo/READER_ELEMENTS.md")
        #expect(doc.header.title.isEmpty == false)
        #expect(doc.modeLimit == .full)
        #expect(doc.readProblem == nil)
        #expect(doc.contentOid?.isEmpty == false)
        #expect(doc.sizeBytes > 4000)
        #expect(doc.meta.stale == false)

        let unreadable = try await Self.detail(client, scope, path: "docs/vendor-evaluation.md")
        #expect(unreadable.readProblem?.kind == .unreadable)
        #expect(unreadable.readProblem?.shownFromCommit?.isEmpty == false)
        let big = try await Self.detail(client, scope, path: "docs/reference/api.md")
        #expect(big.modeLimit == .sourceOnly)
        let empty = try await Self.detail(client, scope, path: "demo/EMPTY.md")
        #expect(empty.empty)

        await #expect(throws: (any Error).self) {
            _ = try await client.api.documentsGet(DocumentsGetParams(scope: scope, docUID: "d_000000000000"))
        }
        await daemon.stop()
    }

    @Test("READER_ELEMENTS and LONG_DOC render trees read to the end")
    func renderToTheEnd() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start(events: "off")
        let scope = try Self.telltaleScope()

        let elements = try await Self.detail(client, scope, path: "demo/READER_ELEMENTS.md")
        let (epages, efirst) = try await Self.renderAll(client, scope, elements)
        let eblocks = epages.flatMap(\.blocks)
        #expect(eblocks.count == Int(epages[0].totalBlocks))
        let kinds = Set(Self.allBlocks(eblocks).map(\.kind))
        for kind in [RenderBlockKind.heading, .paragraph, .list, .callout, .code, .mermaid, .math, .table, .details, .htmlRaw, .footnoteDefinition] {
            #expect(kinds.contains(kind), "READER_ELEMENTS has no \(kind.rawValue) block")
        }
        #expect(epages[0].frontmatter?.properties.isEmpty == false)
        #expect(epages[0].anchors.contains { $0.slug == "custom-id" })
        #expect(epages.dropFirst().allSatisfy { $0.anchors.isEmpty && $0.frontmatter == nil })
        print("DemoReader: first page of READER_ELEMENTS (\(epages[0].blocks.count) blocks) decoded in \(efirst)")

        let long = try await Self.detail(client, scope, path: "demo/LONG_DOC.md")
        let (lpages, lfirst) = try await Self.renderAll(client, scope, long)
        #expect(lpages.count > 1, "LONG_DOC must need several pages")
        #expect(lpages.flatMap(\.blocks).count == Int(lpages[0].totalBlocks))
        let ids = lpages.flatMap(\.blocks).map(\.id)
        #expect(Set(ids).count == ids.count, "a block was served twice")
        print("DemoReader: first page of LONG_DOC (\(lpages[0].blocks.count) of \(lpages[0].totalBlocks) blocks, \(lpages.count) pages) decoded in \(lfirst)")

        // the over-2 MB document answers in source mode only
        let big = try await Self.detail(client, scope, path: "docs/reference/api.md")
        await #expect(throws: (any Error).self) {
            _ = try await client.api.documentsRender(DocumentsRenderParams(scope: scope, docUID: big.docUID))
        }
        let source = try await client.api.documentsSource(DocumentsSourceParams(scope: scope, docUID: big.docUID))
        #expect(source.lines.isEmpty == false)
        await daemon.stop()
    }

    @Test("overlays pin claims to blocks of the tree, and claims.get answers the evidence card")
    func overlaysAndClaims() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start(events: "off")
        let scope = try Self.telltaleScope()
        let doc = try await Self.detail(client, scope, path: "src/trim/README.md")
        let (pages, _) = try await Self.renderAll(client, scope, doc)
        let blockIDs = Set(Self.allBlocks(pages.flatMap(\.blocks)).map(\.id))
        let overlays = try await client.api.documentsOverlays(DocumentsOverlaysParams(scope: scope, docUID: doc.docUID))
        #expect(overlays.contentOid == doc.contentOid)
        #expect(overlays.overlays.isEmpty == false)
        for overlay in overlays.overlays {
            #expect(blockIDs.contains(overlay.blockID), "overlay names a block the tree does not have")
        }
        let claimPins = overlays.overlays.filter { $0.overlayKind == .claim }
        #expect(claimPins.count == Int(doc.tabCounts.claims))
        let pin = try #require(claimPins.first { $0.claimStatus == .evidenceChanged } ?? claimPins.first)
        let claim = try await client.api.claimsGet(ClaimsGetParams(claimID: #require(pin.claimID)))
        #expect(claim.docUID == doc.docUID)
        #expect(claim.blockID == pin.blockID)
        #expect(claim.supportedBy.isEmpty == false)
        #expect(claim.actions.count == 3)
        #expect(claim.refutationPrefill.subject.isEmpty == false)
        await daemon.stop()
    }

    @Test("Verify: verification, verify, then document.updated.v1 and document.overlays_changed.v1; a repeat replays")
    func verifyAndEvents() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start(events: "off")
        let scope = try Self.telltaleScope()
        let doc = try await Self.detail(client, scope, path: "TRIM_CONTROL.md")
        #expect(doc.clocks.validity.state != .verifiedCurrent)

        let info = try await client.api.documentsVerification(DocumentsVerificationParams(scope: scope, docUID: doc.docUID))
        let deps = info.proposal.dependencies.filter(\.defaultChecked).map(\.dependencyID)
        #expect(deps.isEmpty == false)
        let verify = DocumentsVerifyParams(
            docUID: doc.docUID, commit: info.proposal.headCommit, dependencyIds: deps, note: "checked in the demo",
            meta: WriteMeta(idempotencyKey: "swift-verify-1")
        )

        var seen: [EventKind] = []
        var judgment = ""
        for try await update in await client.subscribe(.documentsDetail(DocumentDetailTopicParams(scope: scope, docUID: doc.docUID))) {
            switch update {
            case let .snapshot(result):
                guard case let .documentsDetail(snapshot) = result.snapshot else {
                    Issue.record("the documents.detail snapshot is not a DocumentDetail")
                    return
                }
                #expect(snapshot.docUID == doc.docUID)
                let result = try await client.api.documentsVerify(verify)
                judgment = result.judgmentID
                #expect(result.validity.state == .verifiedCurrent)
                #expect(result.lockfile.entries.count == deps.count)
            case let .event(event):
                seen.append(event.kind)
                if case let .documentUpdatedV1(updated) = event.data {
                    #expect(updated.clocks.validity.state == .verifiedCurrent)
                    #expect(updated.clocks.freshness.band == .fresh)
                }
            case .reset:
                Issue.record("the subscription was reset")
            }
            if seen.count == 2 {
                break
            }
        }
        #expect(seen == [.documentUpdatedV1, .documentOverlaysChangedV1])

        let again = try await client.api.documentsVerify(verify)
        #expect(again.judgmentID == judgment, "the same idempotency key replays the first result")
        let after = try await Self.detail(client, scope, path: "TRIM_CONTROL.md")
        #expect(after.clocks.validity.state == .verifiedCurrent)
        #expect(after.tabCounts.lock == Int64(deps.count))
        await daemon.stop()
    }

    @Test("documents.list and timeline.list page the telltale repository through the client")
    func browseOps() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start(events: "off")
        let scope = try Self.telltaleScope()
        let meta = RequestMeta(repoID: scope.repoID)

        let first = try await client.api.documentsList(DocumentsListParams(scope: scope, limit: 4, meta: meta))
        #expect(first.items.count == 4)
        #expect(first.items.allSatisfy { !$0.docUID.isEmpty && !$0.kind.isEmpty })
        #expect(first.items.map(\.path) == first.items.map(\.path).sorted())
        let cursor = try #require(first.nextCursor)
        let second = try await client.api.documentsList(DocumentsListParams(scope: scope, cursor: cursor, limit: 4, meta: meta))
        #expect(Set(first.items.map(\.docUID)).isDisjoint(with: second.items.map(\.docUID)))
        let docs = try await client.api.documentsList(DocumentsListParams(scope: scope, pathPrefix: "docs/", kinds: ["markdown"], meta: meta))
        #expect(!docs.items.isEmpty)
        #expect(docs.items.allSatisfy { $0.path.hasPrefix("docs/") && $0.kind == "markdown" })

        let timeline = try await client.api.timelineList(TimelineListParams(scope: scope, limit: 5, meta: meta))
        #expect(!timeline.entries.isEmpty)
        #expect(timeline.entries.map(\.at) == timeline.entries.map(\.at).sorted(by: >), "newest first")
        for entry in timeline.entries where entry.kind == "commit" {
            #expect(entry.commit?.oid.isEmpty == false)
            #expect(!entry.docs.isEmpty)
        }
        await daemon.stop()
    }
}
