import PlumbClient
import PlumbDesign
import SwiftUI

/// One proposal for review (APP_DESIGN 4.5.20): who sent it and when, whether it fits the file now, what the agent
/// says (attested, its own words), earlier decisions and refutations it resembles, the change itself, and the actions.
/// Plain data in, closures out; the pane owns the model.
struct ProposalReviewCard: View {
    struct Actions {
        var apply: () -> Void = {}
        var copyPatch: () -> Void = {}
        var accept: () -> Void = {}
        var pick: (String) -> Void = { _ in }
        var ownWords: (String) -> Void = { _ in }
        var reject: () -> Void = {}
        var decideLater: () -> Void = {}
    }

    let proposal: Proposal
    /// True once `proposals.get` answered (the patch is known).
    let isDetailLoaded: Bool
    let isWorking: Bool
    var actions = Actions()

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            header
            Text(verbatim: proposal.title).font(Font.ds.title3).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            if let path = proposal.path, !path.isEmpty {
                Text(verbatim: path).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                    .textSelection(.enabled)
            }
            fitLine
            rationale
            warnings
            priorMatches
            refutedMatches
            content
            related
            choices
            buttons
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgRaised)
        .clipShape(RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("proposals.card")
    }

    // MARK: Header

    private var header: some View {
        HStack(spacing: DS.Space.xsPlus) {
            Text(verbatim: headerLine).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            if let session = proposal.sessionID, !session.isEmpty {
                Text(verbatim: "· " + ProposalText.session(session)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .help(Text(verbatim: ProposalText.sessionHelp))
            }
        }
        .accessibilityElement(children: .combine)
    }

    private var headerLine: String {
        let date = proposal.createdAt.formatted(date: .abbreviated, time: .shortened)
        return "\(ProposalText.kind(proposal.kind)) \(ProposalText.from(proposal.clientName)) · \(date)"
    }

    // MARK: Fit

    @ViewBuilder private var fitLine: some View {
        switch proposal.status {
        case .pending where proposal.kind == .change:
            statusLine(symbol: "checkmark.circle", tint: Color.ds.signalOk, text: ProposalText.fits, help: ProposalText.fitsHelp)
        case .outdated:
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                statusLine(
                    symbol: "exclamationmark.triangle", tint: Color.ds.signalWatch,
                    text: [ProposalText.outOfDate, proposal.statusNote].compactMap { $0 }.joined(separator: ": "),
                    help: ProposalText.outOfDateHelp
                )
                Text(verbatim: ProposalText.outOfDateNext).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        case .observedInGit:
            statusLine(symbol: "checkmark.circle", tint: Color.ds.labelSecondary, text: proposal.statusNote ?? ProposalText.alreadyThere, help: nil)
        case .expired:
            statusLine(symbol: "clock", tint: Color.ds.labelSecondary, text: proposal.statusNote ?? ProposalText.expired, help: nil)
        case .deferred:
            let date = (proposal.decidedAt ?? proposal.createdAt).formatted(date: .abbreviated, time: .omitted)
            statusLine(
                symbol: "tray", tint: Color.ds.labelSecondary,
                text: [ProposalText.setAside(date), proposal.decisionReason].compactMap { $0 }.joined(separator: ": "), help: nil
            )
        default:
            EmptyView()
        }
    }

    private func statusLine(symbol: String, tint: Color, text: String, help: String?) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Image(systemName: symbol).foregroundStyle(tint).accessibilityHidden(true)
            Text(verbatim: text).foregroundStyle(Color.ds.labelPrimary).fixedSize(horizontal: false, vertical: true)
        }
        .font(Font.ds.callout)
        .help(help.map { Text(verbatim: $0) } ?? Text(verbatim: text))
        .accessibilityElement(children: .combine)
        .accessibilityHint(help.map { Text(verbatim: $0) } ?? Text(verbatim: ""))
    }

    // MARK: What the agent says

    @ViewBuilder private var rationale: some View {
        if let rationale = proposal.rationale, !rationale.isEmpty {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                DSBasisMark(.attested, showsLabel: true)
                Text(verbatim: rationale).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
        }
    }

    @ViewBuilder private var warnings: some View {
        if !proposal.authorityWarnings.isEmpty {
            section(ProposalText.warningsHeading, help: nil) {
                ForEach(proposal.authorityWarnings, id: \.self) { warning in
                    bullet(symbol: "info.circle", tint: Color.ds.signalWatch, text: warning)
                }
            }
        }
    }

    @ViewBuilder private var priorMatches: some View {
        if !proposal.priorMatches.isEmpty {
            section(ProposalText.priorHeading, help: ProposalText.priorHelp) {
                ForEach(Array(proposal.priorMatches.enumerated()), id: \.offset) { _, match in
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                            Text(verbatim: ProposalText.priorLine(title: match.title, status: ProposalText.priorStatus(match.status)))
                                .font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                            Text(verbatim: ProposalText.similarity(match.similarity))
                                .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                                .help(Text(verbatim: ProposalText.priorHelp))
                        }
                        if !match.originalReasoning.isEmpty {
                            Text(verbatim: match.originalReasoning).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    @ViewBuilder private var refutedMatches: some View {
        if !proposal.refutedMatches.isEmpty {
            section(ProposalText.refutedHeading, help: ProposalText.refutedHelp) {
                ForEach(Array(proposal.refutedMatches.enumerated()), id: \.offset) { _, match in
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(verbatim: "“\(match.statement)”").font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                        Text(verbatim: ProposalText.refutedReason(match.reason)).font(Font.ds.caption)
                            .foregroundStyle(Color.ds.labelSecondary)
                        if let correct = match.correctStatement, !correct.isEmpty {
                            Text(verbatim: correct).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                        }
                    }
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    // MARK: The change or the text

    @ViewBuilder private var content: some View {
        if proposal.kind == .change {
            section(ProposalText.whatChanges, help: nil) {
                if let patch = proposal.patch, !patch.isEmpty {
                    ProposalDiffView(patch: patch)
                } else if isDetailLoaded {
                    Text(verbatim: ProposalText.diffNone).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                } else {
                    HStack(spacing: DS.Space.s) {
                        ProgressView().controlSize(.small)
                        Text(verbatim: ProposalText.loadingOne).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        } else if let body = proposal.body, !body.isEmpty {
            section(ProposalText.whatIsProposed, help: nil) {
                Text(verbatim: body).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
        }
    }

    /// A decision with several ways to go shows them as choices (keys 1–9) instead of a bare Accept.
    @ViewBuilder private var choices: some View {
        if proposal.kind != .change, proposal.hasChoices, let options = proposal.options {
            DecisionOptionsView(
                options: options,
                canChoose: proposal.canAccept && !isWorking && isOpen,
                pick: actions.pick,
                ownWords: actions.ownWords
            )
            .id(proposal.proposalID)
        }
    }

    @ViewBuilder private var related: some View {
        if let paths = proposal.relatedPaths, !paths.isEmpty {
            section(ProposalText.otherFiles, help: nil) {
                ForEach(paths, id: \.self) { path in
                    Text(verbatim: path).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary).textSelection(.enabled)
                }
            }
        }
    }

    // MARK: Buttons

    /// Apply Change for a change, Accept for the rest (⌘↩ either way); Copy Patch, Reject…, Decide Later. No
    /// prominent button (Today's rule): the person chooses, nothing is the "safe default".
    private var buttons: some View {
        HStack(spacing: DS.Space.s) {
            if proposal.kind == .change {
                Button(ProposalText.apply, action: actions.apply)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(!proposal.canApply || isWorking)
                    .help(Text(verbatim: proposal.canApply ? ProposalText.applyHelp(proposal.path ?? "") : ProposalText.applyUnavailableHelp))
                Button(ProposalText.copyPatch, action: actions.copyPatch)
                    .keyboardShortcut("c", modifiers: [.command, .shift])
                    .disabled(proposal.patch?.isEmpty ?? true)
                    .help(Text(verbatim: ProposalText.copyPatchHelp))
            } else if proposal.canAccept, !proposal.hasChoices {
                Button(ProposalText.accept, action: actions.accept)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(isWorking)
                    .help(Text(verbatim: ProposalText.acceptHelp(proposal.kind)))
            }
            Button(ProposalText.reject, action: actions.reject)
                .keyboardShortcut(.delete, modifiers: .command)
                .disabled(isWorking || !isOpen)
                .help(Text(verbatim: ProposalText.rejectHelp))
            if proposal.status != .deferred {
                Button(ProposalText.later, action: actions.decideLater)
                    .keyboardShortcut("l", modifiers: [.command, .shift])
                    .disabled(isWorking || !isOpen)
                    .help(Text(verbatim: ProposalText.laterHelp))
            }
            if isWorking {
                ProgressView().controlSize(.small).accessibilityLabel(Text(verbatim: ProposalText.working))
            }
        }
        .padding(.top, DS.Space.xs)
    }

    /// Still open to a decision (expired and already-in-the-file proposals are not).
    private var isOpen: Bool { [.pending, .outdated, .deferred].contains(proposal.status) }

    // MARK: Parts

    private func section(_ title: String, help: String?, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: title).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                .help(help.map { Text(verbatim: $0) } ?? Text(verbatim: title))
                .accessibilityAddTraits(.isHeader)
                .accessibilityHint(help.map { Text(verbatim: $0) } ?? Text(verbatim: ""))
            content()
        }
    }

    private func bullet(symbol: String, tint: Color, text: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Image(systemName: symbol).foregroundStyle(tint).accessibilityHidden(true)
            Text(verbatim: text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary).fixedSize(horizontal: false, vertical: true)
        }
    }
}
