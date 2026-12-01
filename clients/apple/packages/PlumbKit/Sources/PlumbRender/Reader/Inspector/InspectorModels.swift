import Foundation
import PlumbClient
import PlumbDesign

// Wire values -> what the inspector draws. Pure functions of the data, the clock and the locale, so the tests
// check every sentence without a view.

/// The fixed order of the About tab (APP_DESIGN 5.7.13): Freshness, Authority, Claims, Findings, References,
/// Implementation, History, Provenance. Branches and AI analysis have no data in this build.
struct InspectorAboutModel: Equatable {
    var freshness: FreshnessSection?
    var authority: AuthoritySection?
    var claims: ClaimsSection?
    var findings: CountSection?
    var references: CountSection?
    var implementation: CountSection?
    var history: HistorySection?
    var provenance: ProvenanceSection?

    /// The sections shown, in the fixed order. A section the data does not support is not here (no empty shells).
    var shownKinds: [InspectorSectionKind] {
        var kinds: [InspectorSectionKind] = []
        if freshness != nil {
            kinds.append(.freshness)
        }
        if authority != nil {
            kinds.append(.authority)
        }
        if claims != nil {
            kinds.append(.claims)
        }
        if findings != nil {
            kinds.append(.findings)
        }
        if references != nil {
            kinds.append(.references)
        }
        if implementation != nil {
            kinds.append(.implementation)
        }
        if history != nil {
            kinds.append(.history)
        }
        if provenance != nil {
            kinds.append(.provenance)
        }
        return kinds
    }

    struct FreshnessSection: Equatable {
        var popover: FreshnessPopoverModel
        var bandWord: String
        var topReason: String?
        var ageText: String
        var validity: DSValidity
        var validityText: String
        var verifiedCommit: String?
    }

    struct AuthoritySection: Equatable {
        struct Reason: Equatable, Identifiable {
            var id: Int
            var text: String
            var weight: String?
            var basis: DSBasis
        }

        var authority: DSAuthority?
        var word: String
        var basis: DSBasis
        var reasons: [Reason]
    }

    struct ClaimsSection: Equatable {
        struct Row: Equatable, Identifiable {
            var state: DSClaimState
            var count: Int
            var id: DSClaimState { state }
        }

        var total: Int
        var supported: Int
        var rows: [Row]
    }

    struct CountSection: Equatable {
        var count: Int
        /// One line of what is inside, when the data has it.
        var detail: String?
        var rows: [SeverityRow] = []
    }

    struct SeverityRow: Equatable, Identifiable {
        var severity: DSSeverity
        var count: Int
        var id: DSSeverity { severity }
    }

    struct HistorySection: Equatable {
        var count: Int
        var lastChange: String?
    }

    struct ProvenanceSection: Equatable {
        struct Document: Equatable, Identifiable {
            var docUID: String
            var title: String
            var path: String
            var id: String { docUID }
        }

        var createdBy: ActorInfo?
        var createdByText: String?
        var commit: String?
        var createdAt: String?
        var informedBy: [Document]
        var decisions: [String]
        var verified: String?
        var supersedes: [Document]
        var supersededBy: Document?

        var isEmpty: Bool {
            createdBy == nil && commit == nil && createdAt == nil && informedBy.isEmpty && decisions.isEmpty
                && verified == nil && supersedes.isEmpty && supersededBy == nil
        }
    }
}

extension InspectorAboutModel {
    /// What the About tab shows for one document. `overlays` are the displayed claim and finding pins (they give the
    /// per-state counts the tab counts do not carry).
    init(detail: DocumentDetail, overlays: [RenderOverlay], format: InspectorFormat) {
        let counts = detail.tabCounts
        freshness = Self.freshnessSection(detail, format)
        authority = Self.authoritySection(detail.header.authority)
        claims = Self.claimsSection(counts, overlays)
        findings = counts.findings > 0 ? CountSection(count: Int(counts.findings), rows: Self.severityRows(overlays)) : nil
        references = counts.links > 0 ? CountSection(count: Int(counts.links)) : nil
        implementation = counts.implementation > 0 ? CountSection(count: Int(counts.implementation)) : nil
        history = Self.historySection(detail, format)
        let provenance = Self.provenanceSection(detail.provenance, format)
        self.provenance = provenance.isEmpty ? nil : provenance
    }

    static func freshnessSection(_ detail: DocumentDetail, _ format: InspectorFormat) -> FreshnessSection {
        let info = detail.clocks.freshness
        let band = DSFreshnessBand(info.band)
        let validity = detail.clocks.validity
        let validityState = DSValidity(validity.state)
        let age = detail.clocks.age
        let changed = age.changedAt ?? age.createdAt
        let ageText = changed.map { InspectorText.format("freshness.modified", "modified %@", format.relative($0)) }
            ?? InspectorText.string("freshness.ageUnknown", "age unknown")
        var contributions = info.contributions.enumerated().map { index, line in
            FreshnessContribution(id: "\(line.signal.rawValue)-\(index)", kind: contributionKind(line.signal), points: line.points, text: line.detail)
        }
        contributions += info.unscored.enumerated().map { index, signal in
            FreshnessContribution(id: "ai-\(index)", kind: .aiSignal, points: 0, text: signal.text)
        }
        let model = FreshnessPopoverModel(
            band: band,
            explanation: InspectorText.string(
                "freshness.explanation",
                "Freshness measures how much the code around this document moved since it was last verified or written."
            ),
            ageText: ageText,
            validity: validityState,
            validityText: validityText(validity, format),
            contributions: contributions,
            monitoring: info.monitoring.map { FreshnessMonitoring(text: $0.sentence, band: band) },
            reportedScore: info.score.map { Int($0.value) }
        )
        let reason = info.topReason ?? info.contributions.first?.detail
        return FreshnessSection(
            popover: model,
            bandWord: InspectorWords.band(band),
            topReason: reason,
            ageText: ageText,
            validity: validityState,
            validityText: model.validityText,
            verifiedCommit: validity.verified.map { InspectorFormat.short($0.commit) }
        )
    }

    static func contributionKind(_ signal: FreshnessSignal) -> FreshnessContributionKind {
        switch signal {
        case .churn: .drift
        case .missing: .missingSymbol
        case .links: .brokenLink
        case .related: .changedSections
        case .age: .age
        default: .other
        }
    }

    /// "Evidence broken · 1 referenced symbol is missing (last verified a83f21d · 13 Nov)".
    static func validityText(_ validity: ValidityInfo, _ format: InspectorFormat) -> String {
        let state = DSValidity(validity.state)
        var text = InspectorWords.validity(state)
        if let reason = validity.reason, !reason.isEmpty {
            text += " \u{00B7} \(reason)"
        }
        if let stamp = validity.verified {
            let when = "\(InspectorFormat.short(stamp.commit)) \u{00B7} \(format.day(stamp.verifiedAt))"
            text += state == .verifiedCurrent && validity.reason == nil
                ? " \(when)"
                : " (\(InspectorText.format("validity.lastVerified", "last verified %@", when)))"
        }
        return text
    }

    static func authoritySection(_ info: AuthorityInfo) -> AuthoritySection? {
        let authority = DSAuthority(info)
        guard let authority else { return nil }
        let reasons = info.why.enumerated().map { index, line in
            AuthoritySection.Reason(id: index, text: line.text, weight: line.weight.map { PanelsSigned.text($0) }, basis: DSBasis(line.basis))
        }
        return AuthoritySection(authority: authority, word: InspectorWords.authority(authority), basis: DSBasis(info.basis), reasons: reasons)
    }

    static func claimsSection(_ counts: TabCounts, _ overlays: [RenderOverlay]) -> ClaimsSection? {
        guard counts.claims > 0 else { return nil }
        var seen = Set<String>()
        var byState: [DSClaimState: Int] = [:]
        for overlay in overlays {
            guard case let .claim(state) = overlay.state, seen.insert(overlay.id).inserted else { continue }
            byState[state, default: 0] += 1
        }
        let rows = DSClaimState.allCases.compactMap { state in
            byState[state].map { ClaimsSection.Row(state: state, count: $0) }
        }
        return ClaimsSection(total: Int(counts.claims), supported: Int(counts.claimsSupported), rows: rows)
    }

    static func severityRows(_ overlays: [RenderOverlay]) -> [SeverityRow] {
        var seen = Set<String>()
        var bySeverity: [DSSeverity: Int] = [:]
        for overlay in overlays {
            guard case let .finding(severity) = overlay.state, seen.insert(overlay.id).inserted else { continue }
            bySeverity[severity, default: 0] += 1
        }
        return DSSeverity.allCases.compactMap { severity in
            bySeverity[severity].map { SeverityRow(severity: severity, count: $0) }
        }
    }

    static func historySection(_ detail: DocumentDetail, _ format: InspectorFormat) -> HistorySection? {
        guard detail.tabCounts.history > 0 else { return nil }
        let age = detail.clocks.age
        var last: String?
        if let changedAt = age.changedAt {
            let when = format.relative(changedAt)
            last = age.changedCommit.map { "\(InspectorFormat.short($0)) \u{00B7} \(when)" } ?? when
        }
        return HistorySection(count: Int(detail.tabCounts.history), lastChange: last)
    }

    static func provenanceSection(_ provenance: DocumentProvenance, _ format: InspectorFormat) -> ProvenanceSection {
        func document(_ ref: DocRef) -> ProvenanceSection.Document {
            .init(docUID: ref.docUID, title: ref.title ?? ref.path, path: ref.path)
        }
        let creator = provenance.createdBy
        return ProvenanceSection(
            createdBy: creator,
            createdByText: creator.map { $0.isYou == true ? InspectorText.string("actor.youCapitalised", "You") : $0.name },
            commit: provenance.createdCommit.map(InspectorFormat.short),
            createdAt: provenance.createdAt.map(format.day),
            informedBy: provenance.informedBy.map(document),
            decisions: provenance.recordsDecisions.map(\.title),
            verified: provenance.verified.map { stamp in
                InspectorText.format(
                    "provenance.verifiedValue", "%@ · %@ · by %@",
                    format.day(stamp.verifiedAt), InspectorFormat.short(stamp.commit), InspectorWords.actor(stamp.by)
                )
            },
            supersedes: provenance.supersedes.map(document),
            supersededBy: provenance.supersededBy.map(document)
        )
    }
}

enum PanelsSigned {
    /// "+30" and "\u{2212}15" with a true minus, no decimals when whole.
    static func text(_ value: Double) -> String {
        let magnitude = abs(value)
        let number = magnitude == magnitude.rounded() ? String(Int(magnitude)) : String(format: "%.1f", magnitude)
        return value < 0 ? "\u{2212}\(number)" : "+\(number)"
    }
}

// MARK: Links

/// The Connections outline: direction, then kind, tier shown through the basis mark.
struct InspectorConnectionGroups: Equatable {
    struct Entry: Equatable, Identifiable {
        var id: Int
        var title: String
        var detail: String?
        var docUID: String?
        var basis: DSBasis
        var tierWord: String
        var broken: Bool
        var symbol: any DSSymbolName
        var spoken: String

        static func == (lhs: Entry, rhs: Entry) -> Bool {
            lhs.id == rhs.id && lhs.title == rhs.title && lhs.detail == rhs.detail && lhs.docUID == rhs.docUID
                && lhs.basis == rhs.basis && lhs.tierWord == rhs.tierWord && lhs.broken == rhs.broken && lhs.spoken == rhs.spoken
        }
    }

    struct KindGroup: Equatable, Identifiable {
        var kind: ConnectionKind
        var title: String
        var entries: [Entry]
        var id: String { kind.rawValue }
    }

    struct DirectionGroup: Equatable, Identifiable {
        var direction: EdgeDirection
        var title: String
        var kinds: [KindGroup]
        var count: Int { kinds.reduce(0) { $0 + $1.entries.count } }
        var id: String { direction.rawValue }
    }

    var directions: [DirectionGroup]

    init(_ connections: [Connection]) {
        var next = 0
        var grouped: [[(ConnectionKind, [Entry])]] = [[], []]
        for connection in connections {
            let slot = connection.direction == .out ? 0 : 1
            let entry = Self.entry(connection, id: next)
            next += 1
            if let index = grouped[slot].firstIndex(where: { $0.0 == connection.kind }) {
                grouped[slot][index].1.append(entry)
            } else {
                grouped[slot].append((connection.kind, [entry]))
            }
        }
        directions = [(EdgeDirection.out, grouped[0]), (EdgeDirection.in, grouped[1])].compactMap { direction, kinds in
            guard !kinds.isEmpty else { return nil }
            return DirectionGroup(
                direction: direction,
                title: InspectorWords.direction(direction),
                kinds: kinds.map { KindGroup(kind: $0.0, title: InspectorWords.kind($0.0), entries: $0.1) }
            )
        }
    }

    var isEmpty: Bool { directions.isEmpty }

    static func entry(_ connection: Connection, id: Int) -> Entry {
        let title: String
        var detail: String?
        let symbol: any DSSymbolName
        switch connection.targetKind {
        case .document:
            title = connection.doc?.title ?? connection.doc?.path ?? connection.label ?? connection.path ?? ""
            detail = connection.doc?.title == nil ? nil : connection.doc?.path
            symbol = DS.Symbol.Sidebar.documents
        case .symbol:
            title = connection.symbol ?? connection.label ?? ""
            detail = connection.path
            symbol = DS.Symbol.Provenance.claim
        case .url:
            title = connection.label ?? connection.url ?? ""
            detail = connection.label == nil ? nil : connection.url
            symbol = DS.Symbol.Sidebar.search
        default:
            title = connection.label ?? connection.path ?? ""
            detail = connection.label == nil ? nil : connection.path
            symbol = DS.Symbol.Provenance.sourceFile
        }
        let broken = connection.status.map { LivingReferenceState($0) == .broken } ?? false
        let basis = connection.tier.presentationBasis
        let tier = InspectorWords.tier(connection.tier)
        var spoken = "\(title), \(tier), \(InspectorWords.basis(basis).lowercased())"
        if broken {
            spoken += ", " + InspectorText.string("links.broken", "broken")
        }
        return Entry(
            id: id, title: title, detail: detail, docUID: connection.targetKind == .document ? connection.doc?.docUID : nil,
            basis: basis, tierWord: tier, broken: broken, symbol: symbol, spoken: spoken
        )
    }
}

// MARK: History

struct InspectorHistoryRow: Equatable, Identifiable {
    var commit: String
    var short: String
    var summary: String
    var actor: ActorInfo
    var actorText: String
    var when: String
    var added: String
    var removed: String
    var change: String?
    /// The version on screen: nothing to "view at".
    var isCurrent: Bool
    var id: String { commit }

    init(_ commit: HistoryCommit, currentCommit: String?, format: InspectorFormat) {
        self.commit = commit.commit
        short = commit.short
        summary = commit.summary
        actor = commit.actor
        actorText = commit.agent ?? InspectorWords.actor(commit.actor)
        when = format.relative(commit.at)
        let counts = InspectorFormat.signed(added: commit.linesAdded, removed: commit.linesRemoved)
        added = counts.added
        removed = counts.removed
        change = InspectorWords.change(commit.change)
        isCurrent = currentCommit.map { $0 == commit.commit || commit.commit.hasPrefix($0) || $0.hasPrefix(commit.commit) } ?? false
    }

    var spoken: String {
        [short, summary, actorText, when, isCurrent ? InspectorText.string("history.currentSpoken", "current version") : nil]
            .compactMap(\.self).joined(separator: ", ")
    }
}

// MARK: Findings

extension FindingCardState {
    init(_ state: FindingState) {
        switch state {
        case .confirmed: self = .confirmed
        case .suspected: self = .suspected
        case .historical: self = .historical
        case .intentionalException: self = .intentional
        case .dismissed, .suppressed: self = .dismissed
        case .verifiedCorrect: self = .verified
        case .resolved: self = .resolved
        default: self = .suspected
        }
    }

    var isDismissedKind: Bool { self == .dismissed }
}

extension FindingEvidence {
    init(_ reference: EvidenceRef) {
        let kind: PlumbDesign.EvidenceKind = switch reference.kind {
        case .file: .file
        case .symbol: .symbol
        case .commit: .commit
        case .document: .document
        default: .file
        }
        self.init(kind, reference.label, changedSinceVerification: reference.changedSinceVerified ?? false)
    }
}

extension FindingCardModel {
    /// A findings.list row, or the fuller findings.get when it has been read. An AI finding gets its hypothesis
    /// source from the evidence line's derivation; one with no evidence stays unrenderable (the list drops it).
    init(row: FindingRow, detail: FindingDetail?) {
        let line = detail?.evidence.first ?? row.strongestEvidence
        var hypothesis: HypothesisSource?
        if DSBasis(row.basis) == .hypothesis || DSBasis(line.basis) == .hypothesis {
            let derivation = detail?.derivation ?? line.derivation
            hypothesis = HypothesisSource(
                model: derivation?.model ?? detail?.hypothesis?.model ?? "model",
                promptVersion: Int(derivation?.promptVersion ?? detail?.hypothesis?.promptVersion ?? "") ?? 1,
                date: derivation?.generatedAt ?? row.detectedAt
            )
        }
        let evidenceLines = detail?.evidence ?? [row.strongestEvidence]
        let evidence = evidenceLines.flatMap(\.evidence).map(FindingEvidence.init)
        self.init(
            severity: DSSeverity(row.severity),
            state: FindingCardState(row.state),
            title: row.title,
            description: detail?.description ?? line.text,
            evidence: evidence,
            detectedAt: row.detectedAt,
            hypothesis: hypothesis
        )
    }
}

// MARK: Lock

struct InspectorLockModel: Equatable {
    struct Entry: Equatable, Identifiable {
        var id: String
        var kind: String
        var label: String
        var detail: String?
        var hash: String
        var currentHash: String?
        var basis: DSBasis
        var diverged: Bool

        var spoken: String {
            var parts = [kind, label, hash, InspectorWords.basis(basis).lowercased()]
            if diverged {
                parts.append(InspectorText.string("lock.diverged", "changed since it was verified"))
            }
            return parts.joined(separator: ", ")
        }
    }

    var header: String
    var note: String?
    var validity: DSValidity
    var validityText: String
    var entries: [Entry]
    var divergedCount: Int

    /// nil: nothing was ever locked.
    init?(_ info: VerificationInfo, format: InspectorFormat) {
        guard let lockfile = info.lockfile else { return nil }
        header = InspectorText.format(
            "lock.header", "Verified %@ · %@ · by %@",
            InspectorFormat.short(lockfile.commit), format.day(lockfile.verifiedAt), InspectorWords.actor(lockfile.by)
        )
        note = lockfile.note.flatMap { $0.isEmpty ? nil : $0 }
        validity = DSValidity(info.validity.state)
        validityText = InspectorAboutModel.validityText(info.validity, format)
        entries = lockfile.entries.map(Self.entry)
        divergedCount = lockfile.entries.filter(\.diverged).count
    }

    static func entry(_ entry: LockEntry) -> Entry {
        let hash: String = if let signature = entry.signatureHash, let body = entry.bodyHash {
            "sig \(InspectorFormat.short(signature)) body \(InspectorFormat.short(body))"
        } else {
            entry.hash.map(InspectorFormat.short) ?? ""
        }
        let detail = entry.symbol != nil ? entry.path : nil
        return Entry(
            id: entry.dependencyID, kind: InspectorWords.dependency(entry.kind), label: entry.label, detail: detail, hash: hash,
            currentHash: entry.diverged ? entry.currentHash.map(InspectorFormat.short) : nil,
            basis: entry.tier.presentationBasis, diverged: entry.diverged
        )
    }
}
