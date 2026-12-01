import PlumbDesign
import SwiftUI

/// The claim popover (APP_DESIGN 5.7.6): 360 wide. The claim in New York italic, its assertion strength ("Asserted" or
/// "Hedged: ‘nearest relative’"), the repo's own label mapping when there is one, the state, the evidence chips, when it
/// was last verified and the answers. A refuted claim shows the reason, who recorded it and when.
public struct ClaimPopoverView: View {
    public static let width: CGFloat = 360

    private let model: EvidenceCardModel
    private let controller: EvidenceCardController?
    private let notice: String?
    private let busy: Bool

    public init(_ model: EvidenceCardModel, controller: EvidenceCardController? = nil, notice: String? = nil, busy: Bool = false) {
        self.model = model
        self.controller = controller
        self.notice = notice
        self.busy = busy
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            HStack(spacing: DS.Space.xsPlus) {
                ClaimMarker(model.state)
                Text(verbatim: model.state.word).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(model.state.spokenLabel())
            Text(verbatim: "“\(model.text)”")
                .font(Font.ds.cardTitleSerif.italic().weight(.regular)).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: model.strength).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                if let label = model.repoLabel {
                    Text(verbatim: label).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                }
            }
            .accessibilityElement(children: .combine)
            EvidenceChipsView(model: model) { controller?.openCode($0) }
            // A claim not checked yet already says so above; "Never verified" under it would say it twice.
            if model.state != .aiUnchecked {
                Text(verbatim: lastVerified).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
            if let refutation = model.refutation {
                EvidenceRefutation(refutation: refutation)
            }
            if let read = model.aiRead {
                EvidenceAIRead(read: read)
            }
            EvidenceActionRow(model: model, controller: controller, busy: busy)
            EvidenceRefuteEntry(model: model, controller: controller)
            if let notice {
                Text(verbatim: notice).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .padding(DS.Space.l)
        .frame(width: Self.width, alignment: .leading)
        .background(Color.ds.bgRaised)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(model.spokenSummary)
    }

    private var lastVerified: String {
        model.seal.map { EvidenceText.lastVerified(date: $0.date, commit: $0.commit, actor: $0.actor) } ?? EvidenceText.neverVerified
    }
}

/// Loads a claim and shows its popover.
public struct ClaimPopoverHost: View {
    @State private var controller: EvidenceCardController

    public init(controller: EvidenceCardController) {
        _controller = State(initialValue: controller)
    }

    public var body: some View {
        Group {
            switch controller.phase {
            case .loading:
                Text(verbatim: EvidenceText.loading).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .padding(DS.Space.l).frame(width: ClaimPopoverView.width, alignment: .leading)
            case let .failed(error):
                Text(verbatim: error.message).font(Font.ds.caption).foregroundStyle(Color.ds.signalAct)
                    .padding(DS.Space.l).frame(width: ClaimPopoverView.width, alignment: .leading)
            case let .ready(model):
                ClaimPopoverView(model, controller: controller, notice: controller.notice, busy: controller.isBusy)
            }
        }
        .task { await controller.load() }
    }
}
