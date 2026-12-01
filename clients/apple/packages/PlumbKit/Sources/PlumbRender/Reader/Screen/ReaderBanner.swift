import PlumbClient
import PlumbDesign
import SwiftUI

/// One safety banner above the text (APP_DESIGN 4.5.9): what the reader must know before trusting what follows.
public struct ReaderBannerModel: Identifiable, Equatable, Sendable {
    public enum Kind: String, Sendable, Equatable, CaseIterable {
        case superseded
        case historical
        case workingNotes
        case proposal
        case deleted
        case otherBranch
    }

    public var kind: Kind
    public var text: String
    /// What the sentence leaves out in the reader wording (the commit id, the branch name), for a tooltip. Nil when the
    /// sentence says it all.
    public var help: String?
    /// The document that replaced this one (Superseded only).
    public var successor: DocRef?

    public var id: String { kind.rawValue }

    init(kind: Kind, text: String, help: String? = nil, successor: DocRef? = nil) {
        self.kind = kind
        self.text = text
        self.help = help
        self.successor = successor
    }

    /// The banners for what is open, in the daemon's order. A kind this build does not know is left out (it cannot be
    /// worded honestly). A deleted-since-index document always carries the Deleted banner, whether or not the detail
    /// listed it.
    static func models(
        detail: DocumentDetail?, state: ReaderState, formatting: ReaderFormatting, wording: ReaderWording = .technical
    ) -> [ReaderBannerModel] {
        var models = (detail?.banners ?? []).compactMap { model(for: $0, formatting: formatting, wording: wording) }
        if case let .deletedSinceIndex(last) = state, !models.contains(where: { $0.kind == .deleted }) {
            models.append(deleted(commit: last.shortCommit, wording: wording))
        }
        return models
    }

    private static func model(for banner: Banner, formatting: ReaderFormatting, wording: ReaderWording) -> ReaderBannerModel? {
        switch banner.kind {
        case .superseded:
            return superseded(banner, formatting: formatting)
        case .historical:
            let text = if let since = banner.since {
                String(localized: "reader.banner.historical.since \(formatting.shortDate(since))", table: "ReaderScreen", bundle: .module)
            } else {
                String(localized: "reader.banner.historical", table: "ReaderScreen", bundle: .module)
            }
            return ReaderBannerModel(kind: .historical, text: text)
        case .workingNotes:
            return ReaderBannerModel(
                kind: .workingNotes, text: String(localized: "reader.banner.workingNotes", table: "ReaderScreen", bundle: .module)
            )
        case .proposal:
            return ReaderBannerModel(
                kind: .proposal, text: String(localized: "reader.banner.proposal", table: "ReaderScreen", bundle: .module)
            )
        case .deleted:
            return deleted(commit: banner.commit.map { String($0.prefix(7)) }, wording: wording)
        case .otherBranch:
            if wording == .plain {
                // The sentence says it in words; the branch name stays one hover away.
                return ReaderBannerModel(
                    kind: .otherBranch,
                    text: String(localized: "reader.banner.otherBranch.plain", table: "ReaderScreen", bundle: .module),
                    help: banner.branch.map { String(localized: "reader.banner.otherBranch.help \($0)", table: "ReaderScreen", bundle: .module) }
                )
            }
            let text = if let branch = banner.branch {
                String(localized: "reader.banner.otherBranch.on \(branch)", table: "ReaderScreen", bundle: .module)
            } else {
                String(localized: "reader.banner.otherBranch", table: "ReaderScreen", bundle: .module)
            }
            return ReaderBannerModel(kind: .otherBranch, text: text)
        default:
            return nil
        }
    }

    private static func superseded(_ banner: Banner, formatting: ReaderFormatting) -> ReaderBannerModel {
        let text: String
        if let successor = banner.successor {
            let name = successor.title ?? successor.path
            if let since = banner.since {
                text = String(
                    localized: "reader.banner.superseded.bySince \(name) \(formatting.shortDate(since))", table: "ReaderScreen", bundle: .module
                )
            } else {
                text = String(localized: "reader.banner.superseded.by \(name)", table: "ReaderScreen", bundle: .module)
            }
        } else {
            text = String(localized: "reader.banner.superseded", table: "ReaderScreen", bundle: .module)
        }
        return ReaderBannerModel(kind: .superseded, text: text, successor: banner.successor)
    }

    private static func deleted(commit: String?, wording: ReaderWording) -> ReaderBannerModel {
        if wording == .plain {
            // No commit id on the page; it is in the tooltip.
            return ReaderBannerModel(
                kind: .deleted,
                text: String(localized: "reader.banner.deleted", table: "ReaderScreen", bundle: .module),
                help: commit.map { String(localized: "reader.banner.deleted.help \($0)", table: "ReaderScreen", bundle: .module) }
            )
        }
        let text = if let commit {
            String(localized: "reader.banner.deleted.in \(commit)", table: "ReaderScreen", bundle: .module)
        } else {
            String(localized: "reader.banner.deleted", table: "ReaderScreen", bundle: .module)
        }
        return ReaderBannerModel(kind: .deleted, text: text)
    }
}

/// What the screen's buttons do. The screen draws the buttons; the chrome (m6b-27) decides where each goes. A button
/// whose action is nil is not drawn.
public struct ReaderScreenActions {
    /// Opens the document that replaced this one (the banner's Open current).
    public var openSuccessor: (@MainActor (DocRef) -> Void)?
    /// The Compare slot of a superseded document.
    public var compare: (@MainActor () -> Void)?
    /// Shows what referenced a deleted document.
    public var showReferences: (@MainActor () -> Void)?
    /// The Locate... action of the read error.
    public var locate: (@MainActor () -> Void)?
    /// Shows the findings behind the document's sentence (the header sentence opens them when this is set).
    public var showFindings: (@MainActor () -> Void)?
    /// Opens one finding (by id) from the header's statements list. Where nil, the list opens the Findings tab instead.
    public var openFinding: (@MainActor (String) -> Void)?

    public init(
        openSuccessor: (@MainActor (DocRef) -> Void)? = nil,
        compare: (@MainActor () -> Void)? = nil,
        showReferences: (@MainActor () -> Void)? = nil,
        locate: (@MainActor () -> Void)? = nil,
        showFindings: (@MainActor () -> Void)? = nil,
        openFinding: (@MainActor (String) -> Void)? = nil
    ) {
        self.openSuccessor = openSuccessor
        self.compare = compare
        self.showReferences = showReferences
        self.locate = locate
        self.showFindings = showFindings
        self.openFinding = openFinding
    }

    public static var none: ReaderScreenActions { ReaderScreenActions() }
}

/// A banner: a solid strip (never glass; it is reading material), a symbol, one sentence, and the actions of its kind.
public struct ReaderBanner: View {
    let model: ReaderBannerModel
    let actions: ReaderScreenActions

    public init(_ model: ReaderBannerModel, actions: ReaderScreenActions = .none) {
        self.model = model
        self.actions = actions
    }

    private var tone: Color {
        switch model.kind {
        case .superseded, .historical: Color.ds.temporalHistorical
        case .workingNotes, .proposal: Color.ds.hypothesis
        case .deleted: Color.ds.signalAct
        case .otherBranch: Color.ds.labelSecondary
        }
    }

    private var symbol: String {
        switch model.kind {
        case .superseded: DS.Symbol.Authority.superseded.name
        case .historical: DS.Symbol.Authority.historical.name
        case .workingNotes: DS.Symbol.Authority.workingNotes.name
        case .proposal: DS.Symbol.Authority.proposal.name
        case .deleted: "trash"
        case .otherBranch: DS.Symbol.Provenance.branch.name
        }
    }

    public var body: some View {
        HStack(spacing: DS.Space.m) {
            Image(systemName: symbol)
                .foregroundStyle(tone)
                .accessibilityHidden(true)
            Text(verbatim: model.text)
                .font(Font.ds.bodyEmph)
                .foregroundStyle(Color.ds.labelPrimary)
                .frame(maxWidth: .infinity, alignment: .leading)
                .help(model.help ?? "")
            buttons
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgSunken)
        .overlay(alignment: .leading) { Rectangle().fill(tone).frame(width: 3) }
        .overlay(alignment: .bottom) { Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(model.text)
        .accessibilityHint(model.help ?? "")
    }

    @ViewBuilder private var buttons: some View {
        switch model.kind {
        case .superseded:
            if let open = actions.openSuccessor, let successor = model.successor {
                Button { open(successor) } label: { Text("reader.banner.openCurrent", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .help(Text("reader.banner.openCurrent.help", tableName: "ReaderScreen", bundle: .module))
            }
            if let compare = actions.compare {
                Button { compare() } label: { Text("reader.banner.compare", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }
        case .deleted:
            if let show = actions.showReferences {
                Button { show() } label: { Text("reader.banner.showReferences", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }
        default:
            EmptyView()
        }
    }
}
