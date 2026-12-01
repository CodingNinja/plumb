import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

/// The inspector's and the Thread's secondary data: paged lists with cursors, the Lock tab, peeks, source pages and
/// the section diff.
@Suite("ReaderSession panels")
@MainActor
struct ReaderSessionPanelsTests {
    private func panels(_ harness: ReaderHarness) throws -> ReaderPanels {
        try #require(harness.session.panels)
    }

    @Test func nothingLoadsUntilAPanelAsksForIt() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        for method in [
            "documents.connections",
            "documents.history",
            "documents.source",
            "documents.implementation",
            "documents.verification",
            "documents.sectionDiff",
            "findings.list"
        ] {
            #expect(await harness.backend.callCount(method) == 0, "\(method)")
        }
    }

    @Test func connectionsPageWithCursorsAndNeverOffsets() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let first = try await FixtureReaderBackend().documentsConnections(DocumentsConnectionsParams(
            scope: DemoDocs.scope,
            docUID: DemoDocs.longDoc,
            direction: .both
        ))
        #expect(first.nextCursor == "100")
        let second: ConnectionsResult = {
            var page = first
            page.edges = Array(first.edges.prefix(7))
            page.nextCursor = nil
            return page
        }()
        let seen = OSAllocatedUnfairLock<[String?]>(initialState: [])
        await harness.backend.on("documents.connections", DocumentsConnectionsParams.self) { params in
            seen.withLock { $0.append(params.cursor) }
            return params.cursor == nil ? first : second
        }
        let loader = try panels(harness).connections()
        #expect(!loader.hasLoaded)
        await loader.load()
        #expect(loader.items.count == 100)
        #expect(loader.hasMore)
        await loader.load()
        #expect(seen.withLock { $0 } == [nil], "a second load() does not fetch again")
        await loader.loadMore()
        #expect(loader.items.count == 107)
        #expect(!loader.hasMore)
        #expect(seen.withLock { $0 } == [nil, "100"])
        await loader.loadMore()
        #expect(seen.withLock { $0.count } == 2, "no page after the last")
        let params = try #require(await harness.backend.requests("documents.connections", as: DocumentsConnectionsParams.self).first)
        #expect(params.limit == nil)
        #expect(params.direction == .both)
    }

    @Test func eachDirectionHasItsOwnLoader() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        #expect(panels.connections(.out) === panels.connections(.out))
        #expect(panels.connections(.out) !== panels.connections(.in))
    }

    @Test func historyAndImplementationLoadFromTheFixtures() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        await panels.history.load()
        #expect(panels.history.items.count == 1)
        #expect(panels.history.error == nil)
        let implementation = panels.implementation(anchor: nil)
        await implementation.load()
        #expect(implementation.items.count == 12)
        #expect(implementation.items.first?.rank == 1)
        #expect(panels.implementation(anchor: nil) === implementation)
    }

    @Test func implementationAsksForTheAnchorOfTheCurrentSection() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let anchors = OSAllocatedUnfairLock<[String?]>(initialState: [])
        await harness.backend.on("documents.implementation", DocumentsImplementationParams.self) { params in
            anchors.withLock { $0.append(params.anchor) }
            return ImplementationResult(
                anchor: params.anchor,
                items: [],
                nextCursor: nil,
                meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
            )
        }
        let panels = try panels(harness)
        await panels.implementation(anchor: "watchdog").load()
        await panels.implementation(anchor: "rates").load()
        await panels.implementation(anchor: "watchdog").load()
        #expect(anchors.withLock { $0 } == ["watchdog", "rates"])
    }

    @Test func findingsListIsAskedForThisDocument() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let row = try CoreFixtures.decode(FindingDetail.self, "responses/shell/findings.get/\(DemoDocs.ratesFinding).json")
        await harness.backend.on("findings.list", FindingsListParams.self) { _ in
            FindingsListResult(
                findings: [row.finding],
                counts: FindingCounts(
                    confirmed: 1,
                    suspected: 0,
                    historical: 0,
                    intentionalException: 0,
                    dismissed: 0,
                    verifiedCorrect: 0,
                    resolved: 0,
                    suppressed: 0
                ),
                nextCursor: nil, meta: row.meta
            )
        }
        let loader = try panels(harness).findings
        await loader.load()
        #expect(loader.items.map(\.findingID) == [DemoDocs.ratesFinding])
        let sent = try #require(await harness.backend.requests("findings.list", as: FindingsListParams.self).first)
        #expect(sent.docUID == DemoDocs.ratesDoc)
        #expect(sent.scope == DemoDocs.scope)
    }

    @Test func aFailedPageShowsASentenceAndRetries() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        await harness.backend.failNext("documents.history", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        let history = try panels(harness).history
        await history.load()
        #expect(history.error?.kind == .unavailable)
        #expect(history.items.isEmpty)
        await history.load()
        #expect(history.error == nil)
        #expect(history.items.count == 1)
    }

    @Test func theLockTabShowsTheLockfileAndWhichEntriesDiverged() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let info = try #require(await panels(harness).loadVerification())
        #expect(info.lockfile?.entries.count == 1)
        #expect(info.lockfile?.entries.first?.diverged == true)
        #expect(info.lockfile?.entries.first?.kind == .literal)
        #expect(info.validity.state == .evidenceBroken)
        _ = try await panels(harness).loadVerification()
        #expect(await harness.backend.callCount("documents.verification") == 1, "cached until forced")
        _ = try await panels(harness).loadVerification(force: true)
        #expect(await harness.backend.callCount("documents.verification") == 2)
    }

    // MARK: Source and section diff

    @Test func sourcePagesFollowCursorsToTheLastLine() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let source = try panels(harness).source
        await source.load()
        while source.hasMore {
            await source.loadMore()
        }
        #expect(source.items.count == 5206)
        #expect(source.items.last?.number == 5206)
        #expect(source.info?.totalLines == 5206)
        #expect(source.error == nil)
        let cursors = await harness.backend.calls.filter { $0.method == "documents.source" }.map(\.cursor)
        #expect(cursors == [nil, "2000", "4000"])
    }

    @Test func aSourcePageOfAnotherContentVersionStartsOver() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let plain = try FixtureReaderBackend()
        await harness.backend.on("documents.source", DocumentsSourceParams.self) { params in
            var page = try await plain.documentsSource(params)
            if params.cursor != nil {
                page.contentOid = "another"
            }
            return page
        }
        let source = try panels(harness).source
        await source.load()
        await source.loadMore()
        #expect(source.error?.kind == .staleSnapshot)
        #expect(source.items.isEmpty)
        #expect(!source.hasLoaded)
    }

    @Test func theSectionDiffNamesItsBaselineAndFallsBack() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let panels = try panels(harness)
        let verified = panels.sectionDiff(base: .verified)
        await verified.load()
        #expect(verified.items.count == 1)
        #expect(verified.info?.base == .verified)
        #expect(verified.info?.fellBack == false)
        #expect(verified.info?.baseCommit != nil)
        let previous = panels.sectionDiff(base: .previousCommit)
        await previous.load()
        #expect(previous.info?.base == .previousCommit)
        await harness.open(DemoDocs.longDoc)
        let fallback = try self.panels(harness).sectionDiff()
        await fallback.load()
        #expect(fallback.info?.fellBack == true)
        let sent = await harness.backend.requests("documents.sectionDiff", as: DocumentsSectionDiffParams.self)
        #expect(sent.map(\.base) == [.verified, .previousCommit, .verified])
    }

    @Test func aVerifyMovesTheBaselineSoTheDiffLoadsAgain() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let diff = try panels(harness).sectionDiff()
        await diff.load()
        #expect(diff.hasLoaded)
        try await harness.session.verify(dependencyIDs: [], against: "abc")
        #expect(!diff.hasLoaded)
        #expect(diff.items.isEmpty)
        #expect(try panels(harness).baselineGeneration == 1)
    }

    @Test func openingAnotherDocumentStartsFreshPanels() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let first = try panels(harness)
        await first.history.load()
        await harness.open(DemoDocs.ratesDoc)
        let second = try panels(harness)
        #expect(second !== first)
        #expect(second.history.items.isEmpty)
        #expect(second.target.docUID == DemoDocs.ratesDoc)
        harness.session.close()
        #expect(harness.session.panels == nil)
    }

    // MARK: Peeks

    @Test func aCodePeekCarriesLinesAndTheChangedHunks() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        let state = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift")
        guard case let .ready(peek) = state else { Issue.record("expected a peek, got \(state)"); return }
        #expect(peek.path == "Sources/EngineTrim/TrimGovernor.swift")
        #expect(!peek.lines.lines.isEmpty)
        let sent = try #require(await harness.backend.requests("code.peek", as: CodePeekParams.self).first)
        #expect(sent.docUID == DemoDocs.trimReadme)
        #expect(sent.scope == DemoDocs.scope)
        let key = ReaderPanels.peekKey(path: "Sources/EngineTrim/TrimGovernor.swift", lineRange: nil, symbol: nil)
        #expect(panels.peeks[key] == .ready(peek))
        _ = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift")
        #expect(await harness.backend.callCount("code.peek") == 1, "cached")
    }

    @Test func aSymbolAndALineRangeArePeeks() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        guard case let .ready(symbol) = await panels.codePeek(symbol: "kRateHz") else { Issue.record("expected a symbol peek"); return }
        #expect(!symbol.lines.lines.isEmpty)
        guard case let .ready(range) = await panels.codePeek(path: "Sources/EngineTrim/TrimLimits.swift", lineRange: LineRange(start: 1, end: 6)) else {
            Issue.record("expected a range peek")
            return
        }
        #expect(range.lines.startLine == 1)
    }

    @Test func aBlobPlumbdCannotReadIsAnHonestNotAvailable() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        let state = await panels.codePeek(path: "src/gateway/engine_gateway.cpp")
        #expect(state == .notAvailable)
        #expect(state.notice == "Not available in this clone.")
        let key = ReaderPanels.peekKey(path: "src/gateway/engine_gateway.cpp", lineRange: nil, symbol: nil)
        #expect(panels.peeks[key] == .notAvailable)
    }

    @Test func otherPeekFailuresShowTheirSentenceAndAreAskedAgain() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        await harness.backend.failNext("code.peek", PlumbClientError.connectionLost(WebSocketCloseInfo(code: 1006, reason: "gone", byPeer: true)))
        let failed = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift")
        guard case let .failed(error) = failed else { Issue.record("expected a failure, got \(failed)"); return }
        #expect(error.kind == .connectionLost)
        #expect(failed.notice == error.message)
        guard case .ready = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift") else { Issue.record("expected the retry to work"); return }
    }

    @Test func aDocumentLinkPeeksTheTargetsCard() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let panels = try panels(harness)
        guard case let .ready(card) = await panels.docPeek(docUID: DemoDocs.trimControl) else { Issue.record("expected a card"); return }
        #expect(card.path == "TRIM_CONTROL.md")
        #expect(panels.docPeeks[DemoDocs.trimControl] != nil)
        _ = await panels.docPeek(docUID: DemoDocs.trimControl)
        #expect(await harness.backend.calls.filter { $0.method == "documents.get" && $0.docUID == DemoDocs.trimControl }.count == 1)
        #expect(await panels.docPeek(docUID: "d_000000000000").notice != nil)
    }
}
