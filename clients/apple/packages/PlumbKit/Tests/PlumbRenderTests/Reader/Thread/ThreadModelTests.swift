import Foundation
import os
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// The Thread's state: the whole document grouped by heading, the section it highlights, what it asks the daemon, what
/// selecting a row does to the text.
@Suite("Thread model")
@MainActor
struct ThreadModelTests {
    /// The trim README: headings at source offsets 0 (trim-controller-sources), 137 (timing), 607 (limits), 1158 (entry-points).
    private static let timing = 300
    private static let limits = 700
    private static let entryPoints = 1300

    private final class Recorder: @unchecked Sendable {
        let hits = OSAllocatedUnfairLock<[[RenderOverlay]]>(initialState: [])
        let scrolls = OSAllocatedUnfairLock<[Int]>(initialState: [])
        var target: ThreadTextTarget {
            ThreadTextTarget(
                setHits: { [hits] overlays in hits.withLock { $0.append(overlays) } },
                scrollTo: { [scrolls] offset in
                    scrolls.withLock { $0.append(offset) }
                    return true
                }
            )
        }
    }

    private func defaults() -> UserDefaults {
        let suite = "thread-model-tests-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite) ?? .standard
        defaults.removePersistentDomain(forName: suite)
        return defaults
    }

    private func open(
        items: (@Sendable (RenderDocument) -> [ImplementationItem])? = nil,
        debounce: Duration = .milliseconds(5),
        hold: Duration = .zero,
        defaults: UserDefaults? = nil
    ) async throws -> (ReaderHarness, ThreadModel, Recorder) {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let document = try #require(harness.session.document)
        let rows = items?(document) ?? ThreadFixtures.spread(over: document)
        await harness.backend.on("documents.implementation", DocumentsImplementationParams.self) { params in
            ThreadFixtures.result(rows, anchor: params.anchor)
        }
        let recorder = Recorder()
        let model = ThreadModel(
            session: harness.session, textTarget: recorder.target, debounce: debounce, hold: hold, defaults: defaults ?? self.defaults()
        )
        return (harness, model, recorder)
    }

    private func titles(_ model: ThreadModel) -> [String] { model.allGroups.map(\.title) }

    // MARK: Section

    @Test func theSectionComesFromTheHeadingBlockAndItsAnchor() async throws {
        let (harness, _, _) = try await open()
        let document = try #require(harness.session.document)
        #expect(ThreadSection.current(in: document, sourceOffset: 0).anchor == "trim-controller-sources")
        #expect(ThreadSection.current(in: document, sourceOffset: Self.timing).anchor == "timing")
        #expect(ThreadSection.current(in: document, sourceOffset: 606).anchor == "timing")
        #expect(ThreadSection.current(in: document, sourceOffset: 607).anchor == "limits")
        #expect(ThreadSection.current(in: document, sourceOffset: 100_000).anchor == "entry-points")
        #expect(ThreadSection.current(in: nil, sourceOffset: 5) == .wholeDocument)
        #expect(ThreadSection.current(in: document, sourceOffset: Self.timing).blockID != nil)
    }

    // MARK: The whole document, grouped

    @Test func theWholeDocumentIsOneCallAndScrollingThroughEverySectionAsksNothingMore() async throws {
        let (harness, model, _) = try await open()
        await model.load()
        for offset in [10, 200, Self.timing, 606, Self.limits, Self.entryPoints, 20, 5000] {
            model.readingPositionChanged(sourceOffset: offset)
            await model.settled()
        }
        await model.load()
        let requests = await harness.backend.requests("documents.implementation", as: DocumentsImplementationParams.self)
        #expect(requests.count == 1, "one paged whole-document read, never one per section")
        #expect(requests.first?.anchor == nil)
    }

    @Test func rowsAreGroupedByHeadingInDocumentOrderWithTheirCounts() async throws {
        let (_, model, _) = try await open()
        await model.load()
        let groups = model.allGroups
        #expect(groups.map(\.kind) == [.section, .section, .section, .section, .related])
        #expect(groups.map(\.rows.count) == [1, 1, 1, 1, 1])
        #expect(groups[0].rows[0].title == "TrimGovernor" && groups[2].rows[0].title == "TrimGovernor", "discussed in two sections, listed in both")
        #expect(groups[1].rows[0].title == "TrimLimits.swift")
        #expect(groups[3].rows[0].title == "TrimController::tick")
        #expect(groups[4].title == "Related code" && groups[4].rows[0].title == "trim.md")
        #expect(Set(groups.flatMap(\.rows).map(\.listID)).count == 5, "the same symbol in two groups is two rows")
        #expect(groups[0].countText == "1 item")
        let document = try #require(model.session.document)
        let headings = document.blocks.filter { $0.kind == .heading }.map { String($0.text.characters).trimmingCharacters(in: .whitespacesAndNewlines) }
        #expect(Array(titles(model).prefix(4)) == headings)
    }

    @Test func aRowCountsOnlyTheParagraphsOfItsOwnSection() async throws {
        let (_, model, _) = try await open(items: { document in
            let outline = ThreadOutline(document: document)
            let inFirst = document.blocks.filter { outline.entryOfBlock[$0.id] == 0 }.map(\.id)
            let inSecond = document.blocks.filter { outline.entryOfBlock[$0.id] == 1 }.map(\.id)
            var items = ThreadFixtures.items(blocks: [])
            items[0].blockIds = inFirst + inSecond
            return [items[0]]
        })
        await model.load()
        let groups = model.allGroups
        #expect(groups.count == 2)
        #expect(groups[0].rows[0].mentionCount + groups[1].rows[0].mentionCount == groups[0].rows[0].blockIDs.count)
        #expect(groups[0].rows[0].mentionCount < groups[0].rows[0].blockIDs.count)
    }

    @Test func sectionsThatNameNothingAreLeftOut() async throws {
        let (_, model, _) = try await open(items: { document in
            let headings = ThreadOutline(document: document).entries.map(\.id)
            var item = ThreadFixtures.items(blocks: [])[1]
            item.blockIds = [headings[2]]
            return [item]
        })
        await model.load()
        #expect(model.allGroups.count == 1)
        #expect(model.allGroups[0].id == ThreadOutline(document: model.session.document).entries[2].id)
    }

    @Test func rowsWhoseParagraphsHaveNotArrivedYetWaitUnderFurtherDown() async throws {
        let outline = ThreadOutline(document: nil)
        let row = ThreadRowModel(ImplementationItem(
            rank: 1, targetKind: .file, path: "a.swift", tier: .direct, basis: .observed, changedHunks: [], blockIds: ["b_not_yet"]
        ))
        let pending = ThreadGroup.groups(rows: [row], outline: outline, documentIsComplete: false)
        #expect(pending.map(\.kind) == [.later])
        let done = ThreadGroup.groups(rows: [row], outline: outline, documentIsComplete: true)
        #expect(done.map(\.kind) == [.related])
    }

    // MARK: Tracking the reading position

    @Test func crossingAHeadingMovesTheHighlightAfterTheDebounceWithoutReadingAnything() async throws {
        let (harness, model, _) = try await open(debounce: .milliseconds(30))
        await model.load()
        let ids = model.allGroups.map(\.id)
        #expect(model.currentGroupID == ids[0])
        model.readingPositionChanged(sourceOffset: Self.timing)
        #expect(model.currentGroupID == ids[0], "not before the debounce")
        await model.settled()
        #expect(model.section.anchor == "timing")
        #expect(model.currentGroupID == ids[1])
        #expect(await harness.backend.callCount("documents.implementation") == 1)
    }

    @Test func aBurstOfMovesFollowsOnlyTheLastOne() async throws {
        let (_, model, _) = try await open(debounce: .milliseconds(60))
        await model.load()
        model.readingPositionChanged(sourceOffset: 200)
        model.readingPositionChanged(sourceOffset: Self.limits)
        model.readingPositionChanged(sourceOffset: Self.entryPoints)
        await model.settled()
        #expect(model.section.anchor == "entry-points")
    }

    @Test func theNewSectionIsAskedToBeScrolledIntoView() async throws {
        let (_, model, _) = try await open()
        await model.load()
        let first = try #require(model.trackRequest)
        #expect(first.groupID == model.allGroups[0].id && !first.animated, "the first view settles without motion")
        model.follow(sourceOffset: Self.limits)
        let next = try #require(model.trackRequest)
        #expect(next.groupID == model.allGroups[2].id && next.animated && next.serial > first.serial)
        model.follow(sourceOffset: Self.limits + 5)
        #expect(model.trackRequest == next, "inside the same section nothing moves")
    }

    @Test func aSectionThatNamesNothingKeepsTheNearestGroupAboveItInView() async throws {
        let (_, model, _) = try await open(items: { document in
            let headings = ThreadOutline(document: document).entries.map(\.id)
            var item = ThreadFixtures.items(blocks: [])[1]
            item.blockIds = [headings[1]]
            return [item]
        })
        await model.load()
        model.follow(sourceOffset: Self.entryPoints)
        #expect(model.trackTarget == model.allGroups[0].id)
        #expect(model.currentGroupID != model.allGroups[0].id, "nothing is highlighted: the reader is not in that section")
    }

    @Test func thePaneDoesNotMoveWhileTheUserIsScrollingItOrJustWas() async throws {
        let (_, model, _) = try await open(hold: .seconds(3600))
        await model.load()
        let before = try #require(model.trackRequest)
        model.paneScrollingChanged(true)
        model.follow(sourceOffset: Self.timing)
        #expect(model.trackRequest == before, "never jumps under the user's hand")
        #expect(model.section.anchor == "timing", "the highlight still follows")
        model.paneScrollingChanged(false)
        model.follow(sourceOffset: Self.limits)
        #expect(model.trackRequest == before, "and keeps still for a moment after")
    }

    @Test func thePaneFollowsAgainOnceTheUserHasLeftItAlone() async throws {
        let (_, model, _) = try await open(hold: .zero)
        await model.load()
        let before = try #require(model.trackRequest)
        model.paneScrollingChanged(true)
        model.paneScrollingChanged(false)
        model.follow(sourceOffset: Self.timing)
        let after = try #require(model.trackRequest)
        #expect(after.serial > before.serial)
    }

    @Test func aClickInThePaneKeepsItStillWhileTheReaderScrollsToTheParagraph() async throws {
        let (_, model, _) = try await open(hold: .seconds(3600))
        await model.load()
        let before = try #require(model.trackRequest)
        model.select(model.allGroups[2].rows[0])
        model.follow(sourceOffset: Self.limits)
        #expect(model.trackRequest == before)
    }

    // MARK: The filter

    @Test func thisSectionListsOnlyTheReadersGroupAndAllSectionsListsEverything() async throws {
        let (_, model, _) = try await open()
        await model.load()
        guard case let .list(all, _, _) = model.content else { Issue.record("expected a list"); return }
        #expect(all.count == 5)
        model.scope = .thisSection
        model.follow(sourceOffset: Self.limits)
        guard case let .list(only, _, _) = model.content else { Issue.record("expected a list"); return }
        #expect(only.map(\.id) == [model.allGroups[2].id])
        #expect(model.currentTitle == model.allGroups[2].title)
        model.scope = .allSections
        guard case let .list(again, _, _) = model.content else { Issue.record("expected a list"); return }
        #expect(again.count == 5)
    }

    @Test func aSectionWithNothingIsAnEmptyStateOnlyInThisSectionMode() async throws {
        let (_, model, _) = try await open()
        await model.load()
        model.scope = .thisSection
        model.follow(sourceOffset: Self.entryPoints)
        // The fourth heading names one row in the fixture; move to a section that names none instead.
        let (_, sparse, _) = try await open(items: { document in
            let headings = ThreadOutline(document: document).entries.map(\.id)
            var item = ThreadFixtures.items(blocks: [])[1]
            item.blockIds = [headings[0]]
            return [item]
        })
        await sparse.load()
        sparse.scope = .thisSection
        sparse.follow(sourceOffset: Self.timing)
        guard case .emptySection = sparse.content else { Issue.record("expected the empty section, got \(sparse.content)"); return }
        sparse.scope = .allSections
        guard case .list = sparse.content else { Issue.record("expected the list back"); return }
    }

    @Test func theChoiceIsKeptBetweenLaunches() async throws {
        let store = defaults()
        let (harness, model, _) = try await open(defaults: store)
        #expect(model.scope == .allSections)
        model.scope = .thisSection
        let again = ThreadModel(session: harness.session, defaults: store)
        #expect(again.scope == .thisSection)
        again.scope = .allSections
        #expect(ThreadModel(session: harness.session, defaults: store).scope == .allSections)
    }

    @Test func switchingBackToAllSectionsScrollsTheReadersGroupIntoViewEvenRightAfterAClick() async throws {
        let (_, model, _) = try await open(hold: .seconds(3600))
        await model.load()
        model.scope = .thisSection
        model.noteUserInteraction()
        let before = try #require(model.trackRequest)
        model.scope = .allSections
        let after = try #require(model.trackRequest)
        #expect(after.serial > before.serial && !after.animated)
    }

    // MARK: States

    @Test func loadingThenListThenEmptyForADocumentWithNoCode() async throws {
        let (_, model, _) = try await open(items: { _ in [] })
        guard case .loading = model.content else { Issue.record("expected loading first"); return }
        await model.load()
        guard case .empty = model.content else { Issue.record("expected the empty document, got \(model.content)"); return }
    }

    @Test func aRepositoryThatIsStillIndexingIsNotAnEmptyList() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let progress = IndexProgress(repoID: "r", phase: .parse, done: 10, total: 100)
        await harness.backend.on("documents.implementation", DocumentsImplementationParams.self) { _ in
            ImplementationResult(
                anchor: nil, items: [], nextCursor: nil,
                meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: true, indexing: progress)
            )
        }
        let model = ThreadModel(session: harness.session, defaults: defaults())
        await model.load()
        guard case let .indexing(shown) = model.content else { Issue.record("expected indexing, got \(model.content)"); return }
        #expect(shown == progress)
    }

    @Test func aSelectionSurvivesTheReaderMovingToAnotherSection() async throws {
        let (_, model, _) = try await open()
        await model.load()
        let row = model.allGroups[0].rows[0]
        model.select(row)
        model.follow(sourceOffset: Self.limits)
        #expect(model.selectedRowID == row.listID && model.highlight != nil, "stepping through paragraphs crosses sections on purpose")
    }

    // MARK: Rows

    @Test func rowsCarryTheTierAsABasisAndNameTheFileOrSymbol() async throws {
        let (_, model, _) = try await open()
        await model.load()
        let rows = model.rows
        #expect(rows.map(\.rank) == [1, 2, 3, 4])
        #expect(rows.map(\.basis) == [.observed, .observed, .inferred, .hypothesis])
        #expect(rows[0].isSymbol && rows[0].title == "TrimGovernor" && rows[0].detail == ThreadFixtures.governorPath)
        #expect(!rows[1].isSymbol && rows[1].title == "TrimLimits.swift" && rows[1].detail == "Sources/EngineTrim")
        #expect(rows[0].changedSinceVerified && !rows[1].changedSinceVerified)
        #expect(rows[0].peek?.hasChanges == true)
        #expect(rows[2].peek == nil)
        #expect(rows[3].mentionText == nil)
        #expect(rows[0].mentionText == "2 paragraphs")
        #expect(rows[1].mentionText == "1 paragraph")
    }

    @Test func aRowIsReadAsOneSentence() async throws {
        let (_, model, _) = try await open()
        await model.load()
        let spoken = model.rows[0].spokenLabel
        #expect(spoken == "symbol TrimGovernor, in Sources/EngineTrim/TrimGovernor.swift, written in the text, Changed since verified, 2 paragraphs")
    }

    @Test func pagesFollowCursorsAndNeverOffsets() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let seen = OSAllocatedUnfairLock<[String?]>(initialState: [])
        let all = ThreadFixtures.items(blocks: [])
        await harness.backend.on("documents.implementation", DocumentsImplementationParams.self) { params in
            seen.withLock { $0.append(params.cursor) }
            return params.cursor == nil
                ? ThreadFixtures.result(Array(all.prefix(2)), next: "2")
                : ThreadFixtures.result(Array(all.suffix(2)))
        }
        let model = ThreadModel(session: harness.session, defaults: defaults())
        await model.load()
        #expect(model.rows.map(\.rank) == [1, 2, 3, 4], "the pane reads every page itself, to group the rows")
        #expect(model.loader?.hasMore == false)
        #expect(seen.withLock { $0 } == [nil, "2"])
    }

    @Test func aFailedReadShowsASentenceAndRetriesFromTheStart() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let calls = OSAllocatedUnfairLock(initialState: 0)
        await harness.backend.on("documents.implementation", DocumentsImplementationParams.self) { _ in
            if calls.withLock({ $0 += 1; return $0 }) == 1 {
                throw rpcError(.unavailable, key: "error.unavailable", retryable: true)
            }
            return ThreadFixtures.result(ThreadFixtures.items(blocks: []))
        }
        let model = ThreadModel(session: harness.session, defaults: defaults())
        await model.load()
        guard case .failed = model.content else { Issue.record("expected a failure, got \(model.content)"); return }
        await model.reload()
        guard case .list = model.content else { Issue.record("expected the list after retrying, got \(model.content)"); return }
        #expect(!model.rows.isEmpty)
    }

    // MARK: Selecting a row

    @Test func selectingARowHighlightsEveryParagraphThatNamesItAndScrollsToTheFirst() async throws {
        let (harness, model, recorder) = try await open()
        await model.load()
        let document = try #require(harness.session.document)
        let row = model.rows[0]
        model.select(row)
        #expect(model.selectedRowID == row.id)
        let highlight = try #require(model.highlight)
        #expect(highlight.count == 2)
        let hits = try #require(recorder.hits.withLock { $0.last })
        #expect(hits.map(\.blockID) == Array(row.blockIDs))
        #expect(hits.allSatisfy { $0.kind == .searchHit })
        #expect(hits.map(\.state) == [.searchHit(current: true), .searchHit(current: false)])
        let first = try #require(document.block(id: row.blockIDs[0]))
        #expect(hits[0].sourceRange == Int(first.sourceRange.startOffset) ..< Int(first.sourceRange.endOffset))
        #expect(recorder.scrolls.withLock { $0 } == [Int(first.sourceRange.startOffset)])
        #expect(highlight.positionText == "1 of 2")
    }

    @Test func steppingGoesThroughEveryParagraphAndWraps() async throws {
        let (harness, model, recorder) = try await open()
        await model.load()
        let document = try #require(harness.session.document)
        let row = model.rows[0]
        model.select(row)
        model.step(1)
        #expect(model.highlight?.positionText == "2 of 2")
        model.step(1)
        #expect(model.highlight?.positionText == "1 of 2", "wraps past the last paragraph")
        model.step(-1)
        #expect(model.highlight?.positionText == "2 of 2", "and before the first")
        let second = try #require(document.block(id: row.blockIDs[1]))
        #expect(recorder.scrolls.withLock { $0.last } == Int(second.sourceRange.startOffset))
        let last = try #require(recorder.hits.withLock { $0.last })
        #expect(last.map(\.state) == [.searchHit(current: false), .searchHit(current: true)])
    }

    @Test func aRowPickedInASectionStartsAtTheParagraphInThatSection() async throws {
        let (harness, model, recorder) = try await open()
        await model.load()
        let document = try #require(harness.session.document)
        let inThird = model.allGroups[2].rows[0]
        #expect(inThird.title == "TrimGovernor")
        model.select(inThird)
        #expect(model.selectedRowID == inThird.listID)
        #expect(model.selectedRowID != model.allGroups[0].rows[0].listID, "the other group's row is not selected")
        #expect(model.highlight?.positionText == "2 of 2")
        let third = try #require(document.block(id: inThird.groupBlockIDs?.first ?? ""))
        #expect(recorder.scrolls.withLock { $0 } == [Int(third.sourceRange.startOffset)])
    }

    @Test func selectingTheSameRowAgainClearsTheHits() async throws {
        let (_, model, recorder) = try await open()
        await model.load()
        let row = model.rows[0]
        model.select(row)
        model.select(row)
        #expect(model.selectedRowID == nil && model.highlight == nil)
        #expect(recorder.hits.withLock { $0.last } == [])
    }

    @Test func aRowNoParagraphNamesIsSelectedWithoutHits() async throws {
        let (_, model, recorder) = try await open()
        await model.load()
        let row = model.rows[3]
        model.select(row)
        #expect(model.selectedRowID == row.id)
        #expect(model.highlight == nil)
        #expect(recorder.scrolls.withLock { $0 }.isEmpty)
        model.step(1)
        #expect(recorder.scrolls.withLock { $0 }.isEmpty, "nothing to step through")
    }

    @Test func blocksOfAPageThatIsNotInstalledYetAreCounted() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let real = try #require(harness.session.document).blocks[0].id
        let row = ThreadRowModel(ImplementationItem(
            rank: 1, targetKind: .file, path: "a.swift", tier: .direct, basis: .observed, changedHunks: [], blockIds: [real, "b_not_yet"]
        ))
        let highlight = try #require(ThreadHighlight(row: row, document: harness.session.document))
        #expect(highlight.count == 1 && highlight.unloaded == 1)
        #expect(ThreadHighlight(row: ThreadRowModel(ImplementationItem(
            rank: 1, targetKind: .file, path: "a.swift", tier: .direct, basis: .observed, changedHunks: [], blockIds: ["b_not_yet"]
        )), document: harness.session.document) == nil)
    }
}

@Suite("Thread catalog")
struct ThreadCatalogTests {
    @Test func theCatalogHoldsEveryStringTheCodeAsksFor() throws {
        let sources = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/PlumbRender")
        let catalogData = try Data(contentsOf: sources.appendingPathComponent("Resources/ReaderThread.xcstrings"))
        let catalog = try #require(JSONSerialization.jsonObject(with: catalogData) as? [String: Any])
        let strings = try #require(catalog["strings"] as? [String: [String: Any]])
        let folder = sources.appendingPathComponent("Reader/Thread")
        let pattern = try NSRegularExpression(pattern: #"ThreadText\.(?:string|format)\(\s*"([^"]+)",\s*"((?:[^"\\]|\\.)*)""#)
        var asked = Set<String>()
        for file in try FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil) where file.pathExtension == "swift" {
            let text = try String(contentsOf: file, encoding: .utf8)
            for match in pattern.matches(in: text, range: NSRange(text.startIndex..., in: text)) {
                let key = try String(text[#require(Range(match.range(at: 1), in: text))])
                // A key built from a name (`"wording.\\(name)"`, pp-19's two-register pairs) is checked by ReaderWording's own tests.
                if key.contains("\\(") { continue }
                var fallback = try String(text[#require(Range(match.range(at: 2), in: text))])
                for scalar in ["\\u{00B7}": "\u{00B7}", "\\u{2026}": "\u{2026}", "\\u{2212}": "\u{2212}", "\\u{2019}": "\u{2019}"] {
                    fallback = fallback.replacingOccurrences(of: scalar.key, with: scalar.value)
                }
                let entry = try #require(strings[key], "\(key) is missing from ReaderThread.xcstrings")
                let localizations = entry["localizations"] as? [String: Any]
                let value = ((localizations?["en"] as? [String: Any])?["stringUnit"] as? [String: Any])?["value"] as? String
                #expect(value == fallback, "\(key)")
                asked.insert(key)
            }
        }
        #expect(asked.count > 20)
        #expect(asked == Set(strings.keys), "no key in the catalog that the code does not ask for")
    }
}
