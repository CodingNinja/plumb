import PlumbClient
import PlumbDesign
import PlumbRender
@testable import PlumbShell
import Testing

/// Every catalogue value has its own presentation case, and a value a newer daemon adds maps to the honest neutral
/// (decisions/m7a2-01-presentation.md). Iterating `allKnown` makes a catalogue change fail here until it is mapped.
@Suite("Shell presentation mapping")
struct ShellPresentationTests {
    private static let unknown = "value_from_a_newer_daemon"

    @Test("finding states: one card state each, suppressed draws as dismissed, unknown is suspected")
    func findingStates() {
        let mapped = FindingState.allKnown.map { FindingCardState($0) }
        #expect(mapped == [.confirmed, .suspected, .historical, .intentional, .dismissed, .verified, .resolved, .dismissed])
        #expect(Set(mapped) == Set(FindingCardState.allCases))
        #expect(FindingCardState(FindingState(rawValue: Self.unknown)) == .suspected)
    }

    @Test("repository health: each known value distinct, unknown never reads as calm")
    func repoHealth() {
        // The wire value `unknown` (mp-02: not computed) maps to the neutral dot like a value from a newer daemon.
        let known = RepoHealth.allKnown.filter { $0.rawValue != "unknown" }
        let mapped = known.map { ShellRepoHealth($0) }
        #expect(mapped == [.calm, .needsYou, .drifting, .paused, .lostAccess])
        #expect(ShellRepoHealth(.unknown) == .unknown)
        #expect(ShellRepoHealth(RepoHealth(rawValue: Self.unknown)) == .unknown)
        #expect(Set(mapped).count == known.count)
    }

    @Test("item kinds: every catalogue kind has its own case; unknown is other; phone kinds are marked")
    func itemKinds() {
        let mapped = TodayItemKind.allKnown.map { TodayItemKindPresentation($0) }
        #expect(Set(mapped).count == TodayItemKind.allKnown.count)
        #expect(!mapped.contains(.other))
        #expect(mapped.map(\.rawValue) == TodayItemKind.allKnown.map { $0.rawValue.camelCased })
        #expect(TodayItemKindPresentation(TodayItemKind(rawValue: Self.unknown)) == .other)
        #expect(TodayItemKindPresentation.allCases.filter(\.isFromPhone) == [.flaggedFromPhone, .confirmFromPhone])
    }

    @Test("actions: every catalogue action round-trips; an unknown action is not offered")
    func actions() {
        for action in TodayAction.allKnown {
            let kind = TodayActionKind(action)
            #expect(kind?.wire == action, "\(action.rawValue)")
            #expect(kind?.rawValue == action.rawValue.camelCased)
        }
        #expect(TodayActionKind.allCases.count == TodayAction.allKnown.count)
        #expect(TodayActionKind(TodayAction(rawValue: Self.unknown)) == nil)
    }

    @Test("keycaps are exactly the single keys the triage key map judges with")
    func keycaps() {
        for kind in TodayActionKind.allCases {
            guard let keycap = kind.keycap else { continue }
            let command = TriageKeyPress(keycap).command
            switch kind {
            case .fixPrompt: #expect(command == .copyFixPrompt)
            default: #expect(command == .judge(kind.wire, .item), "\(kind) \(keycap)")
            }
        }
        #expect(TodayActionKind.allCases.compactMap(\.keycap) == ["C", "V", "H", "E", "X", "S", "P"])
    }

    @Test("intents: every catalogue intent has a symbol; ones without their own and unknown use the plain document")
    func intents() {
        for intent in Intent.allKnown {
            let symbol = DS.Symbol.Intent(intent)
            let plain = intent == .other || intent == .generatedReference || intent == .lfsPointer || intent.rawValue == "unknown"
            #expect((symbol == .other) == plain, "\(intent.rawValue)")
        }
        #expect(Set(Intent.allKnown.map { DS.Symbol.Intent($0) }) == Set(DS.Symbol.Intent.allCases))
        #expect(DS.Symbol.Intent(Intent(rawValue: Self.unknown)) == .other)
    }

    @Test("receipt changes, gate results, source health and chips: known distinct, unknown neutral")
    func smallEnums() {
        #expect(ReceiptChange.allKnown.map { ReceiptChangeKind($0) } == [.new, .changed, .deleted])
        #expect(ReceiptChangeKind(ReceiptChange(rawValue: Self.unknown)) == .other)
        #expect(GateResult.allKnown.map { SessionGateOutcome($0) } == [.pass, .warn, .fail])
        #expect(SessionGateOutcome(GateResult(rawValue: Self.unknown)) == .unknown)
        #expect(SourceHealth.allKnown.map { SourceHealthPresentation($0) } == [.ok, .drifting, .competing, .conflict])
        #expect(SourceHealthPresentation(SourceHealth(rawValue: Self.unknown)) == .unknown)
        #expect(TodayChip.allKnown.map { TodayChipKind($0)?.wire } == TodayChip.allKnown)
        #expect(TodayChipKind.allCases.count == TodayChip.allKnown.count)
        #expect(TodayChipKind(TodayChip(rawValue: Self.unknown)) == nil)
    }

    @Test("PlumbRender's mapping is the one reused for basis, severity, authority (+ contested) and lifecycle")
    func reusedMappings() {
        #expect(DSBasis(Basis(rawValue: Self.unknown)) == .hypothesis)
        #expect(DSSeverity(Severity(rawValue: Self.unknown)) == .info)
        #expect(DSAuthority(AuthorityLabel(rawValue: Self.unknown)) == nil)
        #expect(DSAuthority(AuthorityInfo(label: .current, basis: .inferred, contested: true, why: [])) == .contested)
        #expect(DSLifecycle(Lifecycle(rawValue: Self.unknown)) == nil)
    }
}

private extension String {
    /// "flagged_from_phone" -> "flaggedFromPhone".
    var camelCased: String {
        let parts = split(separator: "_")
        return (parts.first.map(String.init) ?? "") + parts.dropFirst().map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined()
    }
}
