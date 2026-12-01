import PlumbClient
@testable import PlumbShell
import Testing

/// The footer's three indexing looks, from the runs the index.progress topic reports (mp-21): determinate when the
/// total is known, "Indexing…" while it is not, hidden at idle.
struct SidebarFooterTests {
    private func run(_ repo: String, _ phase: IndexPhase, _ done: Int64, _ total: Int64) -> IndexProgress {
        IndexProgress(repoID: repo, phase: phase, done: done, total: total)
    }

    @Test("a run with a total is determinate: 412 of 2,300")
    func determinate() {
        #expect(SidebarFooter.forRuns([run("a", .parse, 412, 2300)]) == .indexing(done: 412, total: 2300))
    }

    @Test("a run with no total yet is indeterminate, never 0 of 0")
    func indeterminate() {
        #expect(SidebarFooter.forRuns([run("a", .derive, 0, 0)]) == .indexingUnknown)
        #expect(SidebarFooter.forCount(done: 0, total: 0) == .indexingUnknown)
    }

    @Test("the checking phase says checking, not files, and its bar can sit part way through the first copy")
    func checking() {
        #expect(SidebarFooter.forRuns([run("a", .derive, 400, 2000)]) == .checking(done: 400, total: 2000))
        #expect(SidebarFooter.forRuns([run("a", .derive, 9000, 2000)]) == .checking(done: 2000, total: 2000))
    }

    @Test("no run means no indexing footer")
    func hidden() {
        #expect(SidebarFooter.forRuns([]) == nil)
    }

    @Test("done never shows past the total")
    func clamped() {
        #expect(SidebarFooter.forCount(done: 50, total: 40) == .indexing(done: 40, total: 40))
    }

    @Test("several runs add up, unless one has no total")
    func severalRuns() {
        let both = [run("a", .parse, 10, 100), run("b", .parse, 5, 20)]
        #expect(SidebarFooter.forRuns(both) == .indexing(done: 15, total: 120))
        let one = [run("a", .parse, 10, 100), run("b", .derive, 0, 0)]
        #expect(SidebarFooter.forRuns(one) == .indexingUnknown)
    }

    @Test("the phase word is given only when the runs share a phase")
    func phaseWords() {
        #expect(SidebarFooter.phaseWord(runs: [run("a", .parse, 1, 2)]) != nil)
        #expect(SidebarFooter.phaseWord(runs: [run("a", .parse, 1, 2), run("b", .derive, 0, 0)]) == nil)
        #expect(SidebarFooter.phaseWord(runs: []) == nil)
    }
}
