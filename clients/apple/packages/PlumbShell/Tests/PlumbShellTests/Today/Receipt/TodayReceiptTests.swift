import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@MainActor
@Suite("TodayReceipt")
struct TodayReceiptTests {
    static func receipt(read: Int64 = 12, added: Int64 = 1, changed: Int64 = 1, stale: Int64 = 2, ended: Bool = true) -> SessionReceipt {
        SessionReceipt(
            sessionID: "s1", agent: "Claude Code", startedAt: Date(timeIntervalSince1970: 0), endedAt: ended ? Date(timeIntervalSince1970: 60) : nil,
            commits: 1, docsAdded: added, docsChanged: changed, docsRead: read, staleReadCount: stale,
            entries: [], staleReads: [], couldNotVerify: ["the build"]
        )
    }

    /// The text tests need the compiled string catalogs. When they are missing, say so as a warning instead of passing silently.
    static func catalogsCompiled() -> Bool {
        let ok = ShellText.isCompiled(table: ShellText.todayReceiptTable)
        if !ok { Issue.record("Receipt text not checked: string catalogs are not compiled (run make test-shell)", severity: .warning) }
        return ok
    }

    @Test("the receipt lines read as sentences")
    func lines() {
        guard Self.catalogsCompiled() else { return }
        let r = Self.receipt()
        #expect(TodayReceiptWords.headline(r) == "Claude Code finished \u{00B7} 2 documents changed")
        #expect(TodayReceiptWords.read(r) == "Read 12 documents.")
        #expect(TodayReceiptWords.outOfDate(r) == "2 documents it read were out of date.")
        #expect(TodayReceiptWords.outOfDate(Self.receipt(stale: 0)) == "None of the documents it read were out of date.")
        #expect(TodayReceiptWords.headline(Self.receipt(ended: false)).hasPrefix("Claude Code is still working"))
    }

    @Test("the summary carries the read, changed, out of date and could-not-verify lines")
    func summary() {
        guard Self.catalogsCompiled() else { return }
        let text = TodayReceiptWords.summary(Self.receipt(), agent: nil)
        #expect(text.contains("Read 12 documents."))
        #expect(text.contains("1 added, 1 changed."))
        #expect(text.contains("2 documents it read were out of date."))
        #expect(text.contains("- the build"))
    }

    @Test("every action has a distinct keyboard shortcut and a tooltip")
    func keyboard() {
        let keys = TodayReceiptAction.allCases.map { "\($0.shortcut.key.character)\($0.shortcut.modifiers.rawValue)" }
        #expect(Set(keys).count == 3)
        for action in TodayReceiptAction.allCases { #expect(!action.help.isEmpty && !action.title.isEmpty) }
    }

    @Test("Open Agents Page, Copy Summary and Acknowledge each do their one job")
    func actions() async throws {
        var opened = 0
        var copied: String?
        var acked = 0
        let c = TodayReceiptController(
            summary: { "S" }, openAgents: { opened += 1 }, copy: { copied = $0 }, acknowledge: { acked += 1; return true }
        )
        c.perform(.openAgents)
        c.perform(.copySummary)
        #expect(opened == 1 && copied == "S" && c.phase == .copied)
        c.perform(.acknowledge)
        #expect(c.phase == .acknowledging)
        for _ in 0 ..< 50 where c.phase == .acknowledging { await Task.yield() }
        #expect(acked == 1 && c.phase == .acknowledged && !c.isEnabled(.acknowledge))
    }

    @Test("a failed acknowledge says so and can be tried again")
    func failure() async {
        var ok = false
        let c = TodayReceiptController(summary: { "" }, openAgents: {}, copy: { _ in }, acknowledge: { ok })
        c.perform(.acknowledge)
        for _ in 0 ..< 50 where c.phase == .acknowledging { await Task.yield() }
        #expect(c.phase == .failed)
        ok = true
        c.retry()
        for _ in 0 ..< 50 where c.phase == .acknowledging { await Task.yield() }
        #expect(c.phase == .acknowledged)
    }

    @Test("Copy Summary after Acknowledge keeps the acknowledged state")
    func copyAfterAcknowledge() async {
        var acked = 0
        let c = TodayReceiptController(summary: { "S" }, openAgents: {}, copy: { _ in }, acknowledge: { acked += 1; return true })
        c.perform(.acknowledge)
        for _ in 0 ..< 50 where c.phase == .acknowledging { await Task.yield() }
        c.perform(.copySummary)
        #expect(c.phase == .acknowledged && !c.isEnabled(.acknowledge))
        c.perform(.acknowledge)
        #expect(acked == 1)
    }

    @Test("Copy Summary while acknowledging or after a failure leaves the phase alone")
    func copyKeepsOtherPhases() async {
        let c = TodayReceiptController(summary: { "S" }, openAgents: {}, copy: { _ in }, acknowledge: { false })
        c.perform(.acknowledge)
        c.perform(.copySummary)
        #expect(c.phase == .acknowledging)
        for _ in 0 ..< 50 where c.phase == .acknowledging { await Task.yield() }
        c.perform(.copySummary)
        #expect(c.phase == .failed)
    }
}
