/// PlumbIntelligence: the Mac app's on-device AI worker (APP_DESIGN §11.2-11.4, §11.13; AM1 §5.7).
///
/// plumbd owns the AI job queue. While the Mac app runs, `OnDeviceAIWorker` registers with plumbd as the Apple
/// Foundation Models worker (`on_device: true`), reports power, idle and model state, claims the jobs plumbd offers,
/// runs each in a fresh `LanguageModelSession` with a `@Generable` schema per task, and returns the output for the
/// daemon to check and store as a hypothesis. Nothing leaves the Mac.
///
/// - `OnDeviceModelState`: Apple Intelligence availability in plain words, for Settings.
/// - `OnDeviceAIStatus`: what Settings shows about the worker (observable, main actor).
/// - `OnDeviceAIWorker`: the worker loop; `OnDeviceAIWorker.live(client:)` builds it over a `PlumbClient`.
/// - `AIJobRunner` / `TaskRunner`: one job, model-independent (chunking, budgets, retries, map-reduce).
public enum PlumbIntelligenceModule {
    public static let name = "PlumbIntelligence"
}
