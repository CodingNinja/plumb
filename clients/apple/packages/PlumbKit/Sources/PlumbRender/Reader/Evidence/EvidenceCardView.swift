import PlumbDesign
import SwiftUI

/// The evidence card (APP_DESIGN 4.5.9): unfolds inline under the paragraph, solid `bg.raised`, radius 14. Claim and
/// state, SUPPORTED BY chips with the verified seal, WHAT CHANGED mini-diff, the AI read (only when there is one, always
/// a hypothesis), the answers and Record as refuted. It is a group with one spoken summary; V, C, H and P work only
/// while the card has focus and never under VoiceOver.
public struct EvidenceCardView: View {
    private let model: EvidenceCardModel
    private let controller: EvidenceCardController?
    private let notice: String?
    private let busy: Bool
    private let voiceOverRunning: @MainActor () -> Bool
    var forcedFocus: Bool?

    /// `controller` answers the buttons and keys; without one (snapshots) the card only draws.
    public init(
        _ model: EvidenceCardModel,
        controller: EvidenceCardController? = nil,
        notice: String? = nil,
        busy: Bool = false,
        voiceOverRunning: @escaping @MainActor () -> Bool = EvidenceKey.systemVoiceOverRunning
    ) {
        self.model = model
        self.controller = controller
        self.notice = notice
        self.busy = busy
        self.voiceOverRunning = voiceOverRunning
    }

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            header
            row(EvidenceText.supportedBy) { EvidenceChipsView(model: model) { controller?.openCode($0) } }
            if !model.changes.isEmpty {
                row(EvidenceText.whatChanged) {
                    VStack(alignment: .leading, spacing: DS.Space.s) {
                        ForEach(model.changes) { EvidenceMiniDiff(change: $0) }
                    }
                }
            }
            if let read = model.aiRead {
                row(EvidenceText.aiRead) { EvidenceAIRead(read: read) }
            }
            if let refutation = model.refutation {
                EvidenceRefutation(refutation: refutation)
            }
            EvidenceActionRow(model: model, controller: controller, busy: busy)
            EvidenceRefuteEntry(model: model, controller: controller)
            if let notice {
                Text(verbatim: notice).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .accessibilityAddTraits(.updatesFrequently)
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgRaised, in: shape)
        .dsElevation(.e0, in: shape)
        .dsFocusRing(cornerRadius: DS.Radius.l)
        .onKeyPress(phases: .down) { press in
            guard let key = EvidenceKey.resolve(
                characters: press.characters, hasModifiers: !press.modifiers.isEmpty, voiceOverRunning: voiceOverRunning()
            ), let controller else { return .ignored }
            Task { await controller.handle(key) }
            return .handled
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(model.spokenSummary)
    }

    private var header: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: "“\(model.text)”")
                .font(Font.ds.cardTitleSerif.italic().weight(.regular)).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: DS.Space.s)
            HStack(spacing: DS.Space.xsPlus) {
                ClaimMarker(model.state)
                Text(verbatim: model.state.word).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(model.state.spokenLabel())
        }
    }

    private func row<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            Text(verbatim: title).font(Font.ds.sectionLabel)
                .foregroundStyle(Color.ds.labelTertiary)
                .frame(width: 84, alignment: .leading)
                .accessibilityHidden(true)
            content().frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(title)
    }
}

/// Loads a claim and shows its card: the host puts this under the paragraph.
public struct EvidenceCardHost: View {
    @State private var controller: EvidenceCardController

    public init(controller: EvidenceCardController) {
        _controller = State(initialValue: controller)
    }

    public var body: some View {
        Group {
            switch controller.phase {
            case .loading:
                Text(verbatim: EvidenceText.loading).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .padding(DS.Space.l)
            case let .failed(error):
                Text(verbatim: error.message).font(Font.ds.caption).foregroundStyle(Color.ds.signalAct)
                    .padding(DS.Space.l)
            case let .ready(model):
                EvidenceCardView(model, controller: controller, notice: controller.notice, busy: controller.isBusy)
            }
        }
        .task { await controller.load() }
    }
}

/// The unfold: the card appears under its paragraph with `DS.Motion.standard`; Reduce Motion crossfades instead.
public struct EvidenceCardUnfold<Content: View>: View {
    @Environment(\.motionPolicy) private var motionPolicy
    private let isOpen: Bool
    private let content: Content

    public init(isOpen: Bool, @ViewBuilder content: () -> Content) {
        self.isOpen = isOpen
        self.content = content()
    }

    /// What moves the card: the standard motion, or the 0.15 s crossfade under Reduce Motion.
    public static func animation(reduceMotion: Bool) -> Animation {
        DS.Motion.resolved(DS.Motion.standard, reduceMotion: reduceMotion)
    }

    public static func transition(reduceMotion: Bool) -> AnyTransition {
        reduceMotion ? .opacity : .opacity.combined(with: .move(edge: .top))
    }

    public var body: some View {
        VStack(spacing: 0) {
            if isOpen {
                content.transition(Self.transition(reduceMotion: motionPolicy.reduces))
            }
        }
        .animation(Self.animation(reduceMotion: motionPolicy.reduces), value: isOpen)
    }
}

extension EvidenceCardView {
    func forcing(focus: Bool?) -> EvidenceCardView {
        var copy = self
        copy.forcedFocus = focus
        return copy
    }
}
