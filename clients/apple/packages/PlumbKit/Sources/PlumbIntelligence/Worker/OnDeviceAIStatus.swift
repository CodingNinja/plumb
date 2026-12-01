import Foundation
import Observation

/// What Settings shows about on-device AI: whether Apple's model can run here (in plain words, with the next step)
/// and what the worker is doing. Updated by `OnDeviceAIWorker`; observe it from SwiftUI.
@MainActor
@Observable
public final class OnDeviceAIStatus {
    public private(set) var model: OnDeviceModelState
    public private(set) var phase: OnDeviceAIPhase = .stopped
    /// Jobs answered since launch.
    public private(set) var finished = 0

    public init(model: OnDeviceModelState = SystemModelProbe().state()) {
        self.model = model
    }

    /// One plain sentence about the worker, for under the model's state; nil when there is nothing to add.
    public var activity: String? {
        guard model.isAvailable else { return nil }
        return switch phase {
        case .stopped, .connecting:
            String(localized: "ai.worker.connecting", defaultValue: "Waiting for Plumb's background service.", bundle: .module)
        case .waiting:
            String(
                localized: "ai.worker.waiting",
                defaultValue: "Summaries you open are written right away. Others are written while your Mac is plugged in and idle.",
                bundle: .module
            )
        case let .working(task):
            switch task {
            case .changeExplain:
                String(localized: "ai.worker.working.change", defaultValue: "Explaining a change on this Mac…", bundle: .module)
            case .answerCite:
                String(localized: "ai.worker.working.answer", defaultValue: "Writing an answer on this Mac…", bundle: .module)
            case .duplicateAdjudicate:
                String(localized: "ai.worker.working.duplicate", defaultValue: "Comparing similar documents on this Mac…", bundle: .module)
            case .contradictionCheck:
                String(localized: "ai.worker.working.contradiction", defaultValue: "Checking two statements on this Mac…", bundle: .module)
            case .fixPromptDraft:
                String(localized: "ai.worker.working.fix", defaultValue: "Drafting a fix prompt on this Mac…", bundle: .module)
            default:
                String(localized: "ai.worker.working.summary", defaultValue: "Writing a summary on this Mac…", bundle: .module)
            }
        }
    }

    /// Applies a worker update (from any thread).
    public nonisolated func apply(_ update: OnDeviceAIWorkerUpdate) {
        Task { @MainActor in
            self.model = update.model
            self.phase = update.phase
            self.finished = update.finished
        }
    }
}
