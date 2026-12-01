import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// BUILD_PROMPT §6 M6 acceptance: a 5k-line document reaches first paint in at most 150 ms (APP_DESIGN §4.5.9), recorded as a PERF-WARN.
/// First paint = decode the first documents.render page's JSON -> RenderService builds it -> bridge and install
/// into the reader -> lay out the first viewport. Later pages append off the critical path.
@MainActor
@Suite("First paint", .serialized)
struct FirstPaintTests {
    static let budgetMilliseconds = 150.0
    static let runs = 5
    static let viewSize = CGSize(width: 1440, height: 900)

    @Test func longDocFirstPaintBudgetIsRecorded() async throws {
        let source = try FixturesDemo.data(CoreFixtures.longDocSource)
        let lines = source.reduce(into: 0) { count, byte in count += byte == UInt8(ascii: "\n") ? 1 : 0 }
        try #require(lines >= 5000, "LONG_DOC.md has \(lines) lines; the budget is for a 5,000-line document")
        let firstPage = try FixturesDemo.data(CoreFixtures.longDocPages[0])

        // Every run counts (the first one includes loading fonts and the asset catalog); the median keeps one cold
        // run from deciding.
        var samples: [Double] = []
        var walls: [Double] = []
        for _ in 0 ..< Self.runs {
            let run = try await firstPaint(firstPage)
            samples.append(run.stages)
            walls.append(run.wall)
        }
        let median = samples.sorted()[samples.count / 2]
        let wallMedian = walls.sorted()[walls.count / 2]
        let loadText = PerfWarn.loadAverage()
        let runs = samples.map { String(format: "%.1f", $0) }.joined(separator: ", ")
        print("first paint (work only, excludes main-actor queueing): median \(String(format: "%.1f", median)) ms (load \(loadText)) runs \(runs); wall median \(String(format: "%.1f", wallMedian)) ms")
        // PO rule 2026-11-25 (decisions/lead-33-timing-checks-warn-only.md): a timing budget only warns, in gates and
        // in acceptance alike, because the laptop is often busy with other work. No strict mode.
        PerfWarn.check("first-paint.work-median", measured: median, budget: Self.budgetMilliseconds)
        PerfWarn.check("first-paint.wall-median", measured: wallMedian, budget: Self.budgetMilliseconds)
    }

    /// One first paint in a fresh reader (made before the clock starts: the window exists before a document opens).
    ///
    /// Each stage is timed where it runs: decoding, install and the viewport layout on the main actor, the build on
    /// RenderService and the bridging off the main actor, each including its actor hop. The time a continuation waits
    /// for the main actor while other tests of this process hold it is not counted: the app's main actor is not busy
    /// with test suites when it opens a document (decisions/m6b-05-first-paint-measure.md). The end-to-end wall time is
    /// printed next to it.
    private func firstPaint(_ json: Data) async throws -> (stages: Double, wall: Double) {
        let harness = TextKitHarness(size: Self.viewSize)
        defer { harness.close() }
        let clock = ContinuousClock()
        let wallStart = clock.now
        var start = clock.now
        let page = try PlumbCoding.makeDecoder().decode(RenderPage.self, from: json)
        let decode = clock.now - start
        let (document, build) = try await Self.timed { try await RenderService().build(firstPage: page, context: .standard, extensions: .core) }
        let (prepared, bridge) = try await Self.timed { try await ReaderInstallableText.prepared(document, context: .standard, extensions: .core) }
        start = clock.now
        try harness.reader.install(prepared, document: document)
        harness.reader.layoutViewport()
        let paint = clock.now - start
        let wall = clock.now - wallStart
        // What was measured really is a first page with the first viewport laid out.
        #expect(!document.isComplete, "later pages append off the critical path")
        let viewport = harness.reader.textLayoutManager.textViewportLayoutController.viewportRange
        #expect(viewport != nil && viewport?.isEmpty == false)
        #expect(harness.reader.installedBlocks == document.blocks.count)
        return (Self.milliseconds(decode + build + bridge + paint), Self.milliseconds(wall))
    }

    /// Runs `work` off the main actor and times it there.
    nonisolated private static func timed<T: Sendable>(_ work: @escaping @Sendable () async throws -> T) async throws -> (T, Duration) {
        try await Task.detached {
            let clock = ContinuousClock()
            let start = clock.now
            let value = try await work()
            return (value, clock.now - start)
        }.value
    }

    nonisolated private static func milliseconds(_ duration: Duration) -> Double {
        Double(duration.components.seconds) * 1000 + Double(duration.components.attoseconds) / 1e15
    }
}
