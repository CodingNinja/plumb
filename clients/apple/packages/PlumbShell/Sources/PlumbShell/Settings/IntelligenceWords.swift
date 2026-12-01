import Foundation
import PlumbClient

/// Plain words of the Intelligence pane (Resources/AIJudging.xcstrings): a task, a route and an outcome as a person
/// would say them, never the wire words.
enum IntelligenceWords {
    static func string(_ key: String.LocalizationValue) -> String { AIJudgingText.text(key) }

    static func task(_ task: AITask) -> String {
        switch task {
        case .docSummarize: string("intel.task.doc_summarize")
        case .changeExplain: string("intel.task.change_explain")
        case .answerCite: string("intel.task.answer_cite")
        case .duplicateAdjudicate: string("intel.task.duplicate_adjudicate")
        case .contradictionCheck: string("intel.task.contradiction_check")
        case .fixPromptDraft: string("intel.task.fix_prompt_draft")
        default: string("intel.task.other")
        }
    }

    /// Where the answer came from.
    static func route(_ route: String) -> String {
        switch route {
        case "apple.foundation-models": return string("intel.route.model")
        case "cache": return string("intel.route.cache")
        case "replay": return string("intel.route.replay")
        case "queued": return string("intel.route.queued")
        default:
            if route.hasPrefix("skipped") { return string("intel.route.skipped") }
            return string("intel.route.other")
        }
    }

    static func outcome(_ outcome: String) -> String {
        switch outcome {
        case "ok": string("intel.outcome.ok")
        case "queued": string("intel.outcome.queued")
        case "skipped": string("intel.outcome.skipped")
        case "failed", "refused", "invalid": string("intel.outcome.failed")
        default: string("intel.outcome.other")
        }
    }

    /// Why the queued jobs are or aren't running, with the next step: the sentence under the counts. Nil when nothing
    /// is queued.
    static func waiting(_ result: AIActivityResult) -> String? {
        guard result.queued > 0 else { return nil }
        if result.running > 0 { return string("intel.activity.why.working") }
        switch result.waitingReason {
        case .aiOff?: return string("intel.activity.why.ai_off")
        case .noWorker?: return string("intel.activity.why.no_worker")
        case .modelNotReady?: return string("intel.activity.why.model_not_ready")
        case nil: return string("intel.activity.why.working")
        default: return string("intel.activity.why.other")
        }
    }

    /// "0 bytes sent": the sentence beside every row.
    static func sent(_ bytes: Int64) -> String {
        bytes == 0 ? string("intel.sent.none") : string("intel.sent.some \(Int(bytes))")
    }

    /// One row as VoiceOver reads it.
    static func spoken(_ row: AIActivityRow) -> String {
        [task(row.task), route(row.route), outcome(row.outcome), sent(row.bytesSent), row.at.formatted(date: .abbreviated, time: .shortened)]
            .joined(separator: ". ")
    }

    /// The one status sentence of the pane. The app's own report of this Mac's model decides first (it is what the
    /// worker runs on); plumbd's worker list decides when the app gives no report (a preview, a test host).
    @MainActor
    static func availability(enabled: Bool, activityRead: Bool, workers: [AIWorkerInfo], device: (any OnDeviceModelReporting)?) -> String {
        if !enabled { return string("intel.avail.off") }
        if let device {
            return device.modelIsAvailable
                ? string("intel.avail.ready")
                : string("intel.avail.unavailable \(device.modelDetail)")
        }
        guard activityRead else { return string("intel.avail.unknown") }
        guard let worker = workers.first else { return string("intel.avail.notRunning") }
        if worker.conditions.ready { return string("intel.avail.ready") }
        return AIReadingState.offText(worker.conditions.reason ?? .modelNotReady)
    }
}
