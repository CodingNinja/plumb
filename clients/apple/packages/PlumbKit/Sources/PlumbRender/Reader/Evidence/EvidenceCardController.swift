import Foundation
import Observation
import PlumbClient
#if canImport(AppKit)
import AppKit
#elseif canImport(UIKit)
import UIKit
#endif

/// What the card and the popover hand back to their host: the things only the screen can do.
public struct EvidenceCardHooks {
    /// Opens the file behind a chip (Open code, ⌘E, or a click on a chip).
    public var openCode: (EvidenceCardModel.Chip) -> Void
    /// Opens the Record as refuted sheet (m6b-23) for a claim. The host maps this to the session intent that
    /// presents the sheet; the card never records anything itself.
    public var recordRefuted: (String) -> Void
    /// Puts text on the pasteboard.
    public var copy: (String) -> Void

    public init(
        openCode: @escaping (EvidenceCardModel.Chip) -> Void = { _ in },
        recordRefuted: @escaping (String) -> Void = { _ in },
        copy: @escaping (String) -> Void = EvidenceCardHooks.copyToPasteboard
    ) {
        self.openCode = openCode
        self.recordRefuted = recordRefuted
        self.copy = copy
    }

    public static func copyToPasteboard(_ text: String) {
        #if canImport(AppKit)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        #elseif canImport(UIKit)
        UIPasteboard.general.string = text
        #endif
    }
}

/// Loads one claim and answers for it: the model behind an unfolded evidence card or an open claim popover.
@MainActor
@Observable
public final class EvidenceCardController {
    public enum Phase: Equatable {
        case loading
        case ready(EvidenceCardModel)
        case failed(ReaderError)
    }

    public let claimID: String
    public private(set) var phase: Phase = .loading
    /// A sentence under the actions: "Fix prompt copied", or why an action did not happen.
    public private(set) var notice: String?
    /// An answer is on its way; the buttons wait.
    public private(set) var isBusy = false

    private let session: ReaderSession
    private let formatting: ReaderFormatting
    private let hooks: EvidenceCardHooks

    public init(claimID: String, session: ReaderSession, formatting: ReaderFormatting = ReaderFormatting(), hooks: EvidenceCardHooks = EvidenceCardHooks()) {
        self.claimID = claimID
        self.session = session
        self.formatting = formatting
        self.hooks = hooks
    }

    public var model: EvidenceCardModel? {
        if case let .ready(model) = phase { model } else { nil }
    }

    /// Reads the claim (cached by the session until a judgment or the commit changes it).
    public func load(force: Bool = false) async {
        if model == nil { phase = .loading }
        do {
            let claim = try await session.loadClaim(claimID, force: force)
            phase = .ready(EvidenceCardModel(claim, formatting: formatting))
        } catch {
            phase = .failed(ReaderError(error))
        }
    }

    /// Still true / It's wrong now / Describes v1. The session sends the finding's evidence hash along; a claim that
    /// changed under the card answers "Finding changed. Review again." and the card reloads to show the new state.
    public func perform(_ action: ReaderFindingAction) async {
        guard let model, model.actions.contains(action), !isBusy else { return }
        isBusy = true
        notice = nil
        defer { isBusy = false }
        do {
            try await session.apply(action, toClaim: claimID)
            await load(force: true)
        } catch {
            notice = ReaderError(error).message
            if (error as? ReaderError)?.kind == .conflict { await load(force: true) }
        }
    }

    /// Copies the deterministic fix prompt of the claim's finding.
    public func copyFixPrompt() async {
        guard let model, model.canCopyFixPrompt, let findingID = model.findingID, !isBusy else { return }
        isBusy = true
        notice = nil
        defer { isBusy = false }
        do {
            hooks.copy(try await session.fixPrompt(findingID: findingID))
            notice = ReaderWording.current().fixCopiedNotice
        } catch {
            notice = ReaderError(error).message
        }
    }

    public func openCode(_ chip: EvidenceCardModel.Chip? = nil) {
        guard let chip = chip ?? model?.codeChip else { return }
        hooks.openCode(chip)
    }

    public func recordRefuted() {
        guard let model, model.canRecordRefuted else { return }
        hooks.recordRefuted(model.claimID)
    }

    /// A letter key on the focused card.
    public func handle(_ key: EvidenceKey) async {
        switch key {
        case let .judge(action): await perform(action)
        case .copyFixPrompt: await copyFixPrompt()
        }
    }
}
