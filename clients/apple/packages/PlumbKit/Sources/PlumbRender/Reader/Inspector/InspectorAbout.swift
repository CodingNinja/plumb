import PlumbClient
import PlumbDesign
import SwiftUI

/// What the About tab can ask the rest of the app to do.
struct InspectorAboutActions {
    var showTab: (InspectorTab) -> Void = { _ in }
    var openDocument: ((String) -> Void)?
    var showImplementation: (() -> Void)?
    var verify: (() -> Void)?
}

/// The About tab: the fixed section stack (APP_DESIGN 5.7.13). Only sections the data supports appear.
struct InspectorAboutView: View {
    let model: InspectorAboutModel
    var actions = InspectorAboutActions()
    var animatesRing = true
    private let reading = ReaderWordingReading()

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            if let freshness = model.freshness {
                freshnessSection(freshness)
            }
            if let authority = model.authority {
                authoritySection(authority)
            }
            if let claims = model.claims {
                claimsSection(claims)
            }
            if let findings = model.findings {
                findingsSection(findings)
            }
            if let references = model.references {
                referencesSection(references)
            }
            if let implementation = model.implementation {
                implementationSection(implementation)
            }
            if let history = model.history {
                historySection(history)
            }
            if let provenance = model.provenance {
                provenanceSection(provenance)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    // MARK: Freshness

    private func freshnessSection(_ section: InspectorAboutModel.FreshnessSection) -> some View {
        InspectorSection(InspectorSectionKind.freshness.title) {
            HStack(alignment: .top, spacing: DS.Space.s) {
                FreshnessIndicator(
                    section.popover, size: .medium, actions: FreshnessPopoverActions(verify: actions.verify), animatesRing: animatesRing
                )
                VStack(alignment: .leading, spacing: DS.Space.xxs) {
                    Text(verbatim: section.bandWord).font(Font.ds.bodyEmph).foregroundStyle(Color.ds.labelPrimary)
                    if let reason = section.topReason {
                        Text(verbatim: reason)
                            .font(Font.ds.callout)
                            .foregroundStyle(Color.ds.labelSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            InspectorRow(InspectorText.string("freshness.age", "Age"), section.ageText)
            InspectorRow(InspectorText.string("freshness.validity", "Validity")) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                    ValidityMark(section.validity)
                    Text(verbatim: section.validityText).fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    // MARK: Authority

    private func authoritySection(_ section: InspectorAboutModel.AuthoritySection) -> some View {
        InspectorSection(InspectorSectionKind.authority.title) {
            HStack(spacing: DS.Space.xs) {
                if let authority = section.authority, authority != .current {
                    DSAuthorityBadge(authority, inferred: section.basis == .inferred)
                } else {
                    Text(verbatim: section.word).font(Font.ds.bodyEmph).foregroundStyle(Color.ds.labelPrimary)
                }
                DSBasisMark(section.basis)
            }
            .accessibilityElement(children: .combine)
            .accessibilityLabel("\(section.word), \(InspectorWords.basis(section.basis).lowercased())")
            .accessibilityAddTraits(.isStaticText)
            ForEach(section.reasons) { reason in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                    if let weight = reason.weight {
                        Text(verbatim: weight)
                            .font(Font.ds.captionMono)
                            .foregroundStyle(Color.ds.labelSecondary)
                            .frame(minWidth: 28, alignment: .trailing)
                    }
                    Text(verbatim: reason.text)
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    // MARK: Claims

    /// "3 of 5 claims have evidence", with the one-claim and all-claims forms said properly.
    static func claimsSummary(supported: Int, total: Int) -> String {
        if total == 1 {
            return supported == 1
                ? InspectorText.string("claims.summary.one", "1 claim, with evidence")
                : InspectorText.string("claims.summary.none.one", "1 claim, no evidence yet")
        }
        if total > 1, supported == total {
            return InspectorText.format("claims.summary.all", "All %lld claims have evidence", total)
        }
        return InspectorText.format("claims.summary", "%1$lld of %2$lld claims have evidence", supported, total)
    }

    private func claimsSection(_ section: InspectorAboutModel.ClaimsSection) -> some View {
        InspectorSection(InspectorSectionKind.claims.title) {
            Text(verbatim: Self.claimsSummary(supported: section.supported, total: section.total))
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
            ForEach(section.rows) { row in
                HStack(spacing: DS.Space.xs) {
                    ClaimMarker(row.state)
                    Text(verbatim: "\(row.count)").font(Font.ds.callout).monospacedDigit()
                    Text(verbatim: InspectorWords.claim(row.state)).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("\(row.count) \(InspectorWords.claim(row.state))")
                .help(row.state.help)
            }
        }
    }

    // MARK: Findings, references, implementation, history

    private func findingsSection(_ section: InspectorAboutModel.CountSection) -> some View {
        InspectorSection(reading.wording.findingsName, count: section.count) {
            ForEach(section.rows) { row in
                HStack(spacing: DS.Space.xs) {
                    SeverityGlyph(row.severity)
                    Text(verbatim: "\(row.count) \(InspectorWords.severity(row.severity))").font(Font.ds.callout)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("\(row.count) \(InspectorWords.severity(row.severity))")
                .help(row.severity.help)
            }
            showButton(reading.wording.showFindingsButton, tab: .findings)
        }
    }

    private func referencesSection(_ section: InspectorAboutModel.CountSection) -> some View {
        InspectorSection(InspectorSectionKind.references.title, count: section.count) {
            showButton(InspectorText.string("about.showLinks", "Show links"), tab: .links)
        }
    }

    private func implementationSection(_ section: InspectorAboutModel.CountSection) -> some View {
        InspectorSection(InspectorSectionKind.implementation.title, count: section.count) {
            if let show = actions.showImplementation {
                Button(InspectorText.string("about.showImplementation", "Show implementation"), action: show)
                    .inspectorLinkStyle().font(Font.ds.callout)
            }
        }
    }

    private func historySection(_ section: InspectorAboutModel.HistorySection) -> some View {
        InspectorSection(InspectorSectionKind.history.title, count: section.count) {
            if let last = section.lastChange {
                InspectorRow(InspectorText.string("history.lastChange", "Last change"), last)
            }
            showButton(InspectorText.string("about.showHistory", "Show history"), tab: .history)
        }
    }

    private func showButton(_ title: String, tab: InspectorTab) -> some View {
        Button(title) { actions.showTab(tab) }.inspectorLinkStyle().font(Font.ds.callout)
            // It switches the inspector's tab, so to VoiceOver it is a button, not a web link: "Show links, link" read
            // the role twice (audit: "Label duplicates role description").
            .accessibilityRemoveTraits(.isLink)
            .accessibilityAddTraits(.isButton)
    }

    // MARK: Provenance

    private func provenanceSection(_ section: InspectorAboutModel.ProvenanceSection) -> some View {
        InspectorSection(InspectorSectionKind.provenance.title) {
            if let creator = section.createdBy, let text = section.createdByText {
                InspectorRow(InspectorText.string("provenance.createdBy", "Created by")) {
                    HStack(spacing: DS.Space.xs) {
                        InspectorActorGlyph(actor: creator)
                        Text(verbatim: text)
                    }
                }
            }
            if let commit = section.commit {
                InspectorRow(InspectorText.string("provenance.commit", "Commit")) {
                    Text(verbatim: commit).font(Font.ds.codeUI)
                }
            }
            if let created = section.createdAt {
                InspectorRow(InspectorText.string("provenance.created", "Created"), created)
            }
            documents(InspectorText.string("provenance.informedBy", "Informed by"), section.informedBy)
            if !section.decisions.isEmpty {
                InspectorRow(InspectorText.string("provenance.decisions", "Records")) {
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        ForEach(section.decisions, id: \.self) { Text(verbatim: $0).fixedSize(horizontal: false, vertical: true) }
                    }
                }
            }
            if let verified = section.verified {
                InspectorRow(InspectorText.string("provenance.verified", "Verified")) {
                    HStack(spacing: DS.Space.xs) {
                        ValidityMark(.verifiedCurrent)
                        Text(verbatim: verified).fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            documents(InspectorText.string("provenance.supersedes", "Supersedes"), section.supersedes)
            documents(InspectorText.string("provenance.supersededBy", "Superseded by"), section.supersededBy.map { [$0] } ?? [])
        }
    }

    @ViewBuilder
    private func documents(_ key: String, _ documents: [InspectorAboutModel.ProvenanceSection.Document]) -> some View {
        if !documents.isEmpty {
            InspectorRow(key) {
                VStack(alignment: .leading, spacing: DS.Space.xxs) {
                    ForEach(documents) { document in
                        if let open = actions.openDocument {
                            Button { open(document.docUID) } label: {
                                Text(verbatim: document.title).fixedSize(horizontal: false, vertical: true)
                            }
                            .inspectorLinkStyle()
                        } else {
                            Text(verbatim: document.title).fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
            }
        }
    }
}
