import AppKit
import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The mark on the page: the span's tint is a rendering attribute (never content), the view scrolls to it, and it goes
/// when the user selects something or scrolls away.
@MainActor
@Suite("Reader text view: evidence")
struct ReaderTextViewEvidenceTests {
    private func focus(_ rig: EvidenceRig, line needle: String, lines count: Int = 1, id: Int = 1) throws -> EvidenceFocus {
        let start = try rig.number(containing: needle)
        let target = EvidenceTarget(lineStart: start, lineEnd: start + count - 1)
        let wanted = rig.lines.filter { Int($0.number) >= target.lineStart && Int($0.number) <= target.lineEnd }
        return EvidenceFocus(
            id: id, target: target, phase: .show, sourceRange: EvidenceSpan.sourceRange(for: target, lines: wanted), lines: wanted, linesRead: true
        )
    }

    private func harness(_ rig: EvidenceRig, size: CGSize = CGSize(width: 700, height: 160)) throws -> TextKitHarness {
        let harness = TextKitHarness(size: size)
        try harness.install(rig.document)
        return harness
    }

    private func tinted(_ harness: TextKitHarness, at text: String) -> Bool {
        let range = harness.range(of: text)
        guard let start = harness.reader.textRange(range.location ..< range.location + 1) else { return false }
        var found = false
        harness.reader.textLayoutManager.enumerateRenderingAttributes(from: start.location, reverse: false) { _, attributes, run in
            // The enumeration also reaches runs after the location; only a run that holds it counts.
            found = run.contains(start.location) && attributes[.backgroundColor] != nil
            return false
        }
        return found
    }

    @Test func theSpanIsTintedAndNothingAroundIt() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        let installed = harness.storage.string
        #expect(harness.reader.showEvidence(try focus(rig, line: "let beta")))
        let range = try #require(harness.reader.evidenceTintedRange)
        #expect((installed as NSString).substring(with: NSRange(location: range.lowerBound, length: range.count)) == "let beta = 2")
        #expect(tinted(harness, at: "let beta"))
        #expect(!tinted(harness, at: "let alpha"))
        #expect(!tinted(harness, at: "let gamma"))
        #expect(harness.storage.string == installed, "the content is not touched")
    }

    @Test func theSpanIsScrolledIntoView() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        #expect(harness.reader.scrollView.contentView.bounds.minY == 0)
        #expect(harness.reader.showEvidence(try focus(rig, line: "Second item")))
        harness.settle()
        let visible = harness.reader.scrollView.contentView.bounds
        let fragment = try #require(harness.fragment(at: "Second item"))
        let frame = harness.frameInTextView(fragment)
        #expect(visible.minY > 0, "scrolled")
        #expect(frame.intersects(visible), "the span is on screen")
        #expect(abs(frame.midY - visible.midY) < 60, "and near the middle")
    }

    @Test func clearingTakesTheTintOffAndKeepsTheOverlays() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        #expect(harness.reader.showEvidence(try focus(rig, line: "let beta")))
        harness.reader.setOverlays([])
        #expect(tinted(harness, at: "let beta"), "an overlay refresh redraws the mark")
        harness.reader.clearEvidence()
        #expect(harness.reader.evidenceTintedRange == nil)
        #expect(!tinted(harness, at: "let beta"))
    }

    @Test func aNewSpanReplacesTheOldOne() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        #expect(harness.reader.showEvidence(try focus(rig, line: "let alpha")))
        #expect(harness.reader.showEvidence(try focus(rig, line: "let gamma", id: 2)))
        #expect(!tinted(harness, at: "let alpha"))
        #expect(tinted(harness, at: "let gamma"))
    }

    @Test func aSelectionDismissesItAndTellsTheOwner() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        var dismissed = 0
        harness.reader.onEvidenceDismissed = { dismissed += 1 }
        #expect(harness.reader.showEvidence(try focus(rig, line: "let beta")))
        #expect(dismissed == 0, "showing it is not the user moving on")
        harness.reader.nsTextView.setSelectedRange(NSRange(location: 0, length: 4))
        #expect(dismissed == 1)
        #expect(harness.reader.evidenceTintedRange == nil)
        #expect(!tinted(harness, at: "let beta"))
        harness.reader.nsTextView.setSelectedRange(NSRange(location: 2, length: 3))
        #expect(dismissed == 1, "only once")
    }

    @Test func scrollingTheSpanOutOfViewDismissesIt() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        var dismissed = 0
        harness.reader.onEvidenceDismissed = { dismissed += 1 }
        #expect(harness.reader.showEvidence(try focus(rig, line: "let beta")))
        harness.reader.dismissEvidenceIfScrolledAway()
        #expect(dismissed == 0, "still on screen")
        _ = harness.reader.scrollTo(renderedOffset: 0)
        harness.reader.dismissEvidenceIfScrolledAway()
        #expect(dismissed == 1)
        #expect(harness.reader.evidenceTintedRange == nil)
    }

    @Test func aViewThatDoesNotHoldTheSpanYetSaysSo() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        var focus = try focus(rig, line: "let beta")
        focus.sourceRange = 900_000 ..< 900_010
        #expect(!harness.reader.showEvidence(focus))
        #expect(harness.reader.evidenceTintedRange == nil)
        var pending = try self.focus(rig, line: "let beta")
        pending.phase = .pending
        #expect(!harness.reader.showEvidence(pending), "only a decided span is marked")
    }

    @Test func aMultiLineSpanIsOneTint() async throws {
        let rig = try await EvidenceRig.make()
        let harness = try harness(rig)
        defer { harness.close() }
        #expect(harness.reader.showEvidence(try focus(rig, line: "let beta", lines: 2)))
        #expect(tinted(harness, at: "let beta") && tinted(harness, at: "let gamma"))
        #expect(!tinted(harness, at: "let alpha"))
    }
}
