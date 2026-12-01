import CoreGraphics
import Foundation
import WebKit

/// What can go wrong inside the offscreen page. Messages are for the failure caption, so they say what happened in a
/// sentence, not a code.
public enum OffscreenWebError: Error, Sendable, Equatable, CustomStringConvertible {
    case contentRulesRejected(String)
    case loadFailed(String)
    case script(String)
    case pdf(String)
    case timedOut(String)
    case resourceMissing(String)

    public var description: String {
        switch self {
        case let .contentRulesRejected(message): "the network block could not be installed: \(message)"
        case let .loadFailed(message): "the page did not load: \(message)"
        case let .script(message): message
        case let .pdf(message): "the PDF could not be made: \(message)"
        case let .timedOut(what): "\(what) took too long"
        case let .resourceMissing(name): "the bundled file \(name) is missing"
        }
    }
}

/// A page the offscreen web view shows: its HTML and the scripts injected before the page's own. `key` names the
/// content; while the key is unchanged the loaded page is reused, so the big scripts are read and parsed once.
public struct OffscreenDocument: Sendable {
    public var key: String
    public var html: String
    /// Script sources, read from bundled files only. Called only when the page has to be (re)loaded.
    public var scripts: @Sendable () throws -> [String]

    public init(key: String, html: String, scripts: @escaping @Sendable () throws -> [String]) {
        self.key = key
        self.html = html
        self.scripts = scripts
    }
}

/// The only WKWebView in Plumb (BUILD_PROMPT §3, never-break #1). It exists to turn bundled JavaScript's output into a
/// vector PDF, and nothing else: it is never in a window, its data store is non-persistent, every network load is
/// blocked by a compiled content rule list, the page comes from `loadHTMLString(_:baseURL: nil)`, scripts come only from
/// bundled files, and its navigation delegate cancels every navigation but our own load. One shared instance; jobs run
/// one at a time.
@MainActor
public final class OffscreenWebRenderer {
    public static let shared = OffscreenWebRenderer()

    /// Hang guard for one web view step (load, script call, PDF). It exists only to catch a web view that never answers,
    /// not to judge speed: on a busy machine a step can legitimately take many seconds, so it is generous. A step that
    /// merely runs slow is logged as a PERF-WARN line and still succeeds.
    public nonisolated static let hangGuard: Duration = .seconds(60)

    /// A step slower than this prints a PERF-WARN line (it never fails the step).
    nonisolated static let slowStep: Duration = .seconds(5)

    /// Time allowed for loading the page, one script call, and making the PDF. These are hang guards, see `hangGuard`.
    public struct Timeouts: Sendable {
        public var load: Duration
        public var script: Duration
        public var pdf: Duration

        public init(load: Duration = OffscreenWebRenderer.hangGuard, script: Duration = OffscreenWebRenderer.hangGuard, pdf: Duration = OffscreenWebRenderer.hangGuard) {
            self.load = load
            self.script = script
            self.pdf = pdf
        }
    }

    /// The compiled rule list: block everything, then lift the block for the page's own `about:` and `data:` content.
    /// (`loadHTMLString` with no base URL is `about:blank`.)
    static let contentRules = """
    [
      {"trigger": {"url-filter": ".*"}, "action": {"type": "block"}},
      {"trigger": {"url-filter": "^about:"}, "action": {"type": "ignore-previous-rules"}},
      {"trigger": {"url-filter": "^data:"}, "action": {"type": "ignore-previous-rules"}}
    ]
    """

    public let timeouts: Timeouts
    /// How many times the page was (re)loaded; tests read it to see that a page is reused.
    public private(set) var loadCount = 0

    private var webView: WKWebView?
    private var loadedKey: String?
    private let navigation = NavigationGuard()
    private var busy = false
    private var waiters: [CheckedContinuation<Void, Never>] = []

    public init(timeouts: Timeouts = Timeouts()) {
        self.timeouts = timeouts
    }

    /// Runs `body` with the document loaded, after every earlier job has finished. A job that throws leaves the page
    /// loaded; a timeout discards the web view, because a script that never returns cannot be cancelled.
    public func withDocument<T: Sendable>(_ document: OffscreenDocument, _ body: @MainActor (OffscreenPage) async throws -> T) async throws -> T {
        await acquire()
        defer { release() }
        let view = try await prepare(document)
        return try await body(OffscreenPage(renderer: self, view: view))
    }

    // MARK: Serialising jobs

    private func acquire() async {
        if !busy {
            busy = true
            return
        }
        await withCheckedContinuation { waiters.append($0) }
    }

    private func release() {
        if waiters.isEmpty {
            busy = false
        } else {
            waiters.removeFirst().resume()
        }
    }

    // MARK: The web view

    private func prepare(_ document: OffscreenDocument) async throws -> WKWebView {
        if let webView, loadedKey == document.key {
            return webView
        }
        discard()
        // The 5 MB Mermaid script is read from disk off the main actor.
        let scripts = try await Task.detached { try document.scripts() }.value
        let view = try await makeWebView(scripts: scripts)
        webView = view
        navigation.allowNextLoad()
        loadCount += 1
        do {
            try await withTimeout(timeouts.load, what: "loading the page") { [navigation] in
                try await navigation.load(document.html, in: view)
            }
        } catch {
            discard()
            throw error
        }
        loadedKey = document.key
        return view
    }

    private func makeWebView(scripts: [String]) async throws -> WKWebView {
        let ruleList: WKContentRuleList
        do {
            guard let compiled = try await WKContentRuleListStore.default().compileContentRuleList(
                forIdentifier: "app.plumb.offscreen.block-network",
                encodedContentRuleList: Self.contentRules
            ) else {
                throw OffscreenWebError.contentRulesRejected("no rule list came back")
            }
            ruleList = compiled
        } catch let error as OffscreenWebError {
            throw error
        } catch {
            throw OffscreenWebError.contentRulesRejected(error.localizedDescription)
        }
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.defaultWebpagePreferences.allowsContentJavaScript = true
        configuration.userContentController.add(ruleList)
        for source in scripts {
            configuration.userContentController.addUserScript(WKUserScript(source: source, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        }
        let view = WKWebView(frame: CGRect(x: 0, y: 0, width: 1024, height: 768), configuration: configuration)
        view.navigationDelegate = navigation
        return view
    }

    fileprivate func discard() {
        webView?.navigationDelegate = nil
        webView?.stopLoading()
        webView = nil
        loadedKey = nil
    }

    // MARK: Page operations

    fileprivate func evaluate(_ functionBody: String, arguments: [String: any Sendable], in view: WKWebView) async throws -> String? {
        do {
            let value = try await withTimeout(timeouts.script, what: "the page script") { @MainActor in
                try await view.callAsyncJavaScript(functionBody, arguments: arguments, in: nil, contentWorld: .page) as? String
            }
            return value
        } catch let error as OffscreenWebError {
            if case .timedOut = error { discard() }
            throw error
        } catch {
            throw OffscreenWebError.script(Self.message(of: error))
        }
    }

    fileprivate func pdf(rect: CGRect, in view: WKWebView) async throws -> Data {
        let configuration = WKPDFConfiguration()
        configuration.rect = rect
        do {
            return try await withTimeout(timeouts.pdf, what: "making the PDF") { @MainActor in
                try await view.pdf(configuration: configuration)
            }
        } catch let error as OffscreenWebError {
            if case .timedOut = error { discard() }
            throw error
        } catch {
            throw OffscreenWebError.pdf(error.localizedDescription)
        }
    }

    private static func warnIfSlow(_ what: String, since started: ContinuousClock.Instant) {
        let elapsed = started.duration(to: .now)
        guard elapsed > slowStep else { return }
        let seconds = Double(elapsed.components.seconds) + Double(elapsed.components.attoseconds) / 1e18
        let load = ProcessInfo.processInfo.systemUptime > 0 ? loadAverage() : 0
        print("PERF-WARN offscreen web view, \(what): \(String(format: "%.1f", seconds)) s (slow-step threshold \(slowStep.components.seconds) s, hang guard \(hangGuard.components.seconds) s, load \(String(format: "%.1f", load)))")
    }

    private static func loadAverage() -> Double {
        var loads = [Double](repeating: 0, count: 1)
        return getloadavg(&loads, 1) == 1 ? loads[0] : 0
    }

    private static func message(of error: Error) -> String {
        let info = (error as NSError).userInfo
        if let text = info["WKJavaScriptExceptionMessage"] as? String {
            return text
        }
        return error.localizedDescription
    }

    /// Races `work` against a timer, both on the main actor. The loser is ignored: a web view call cannot be cancelled.
    /// A step that takes longer than `slowStep` but finishes prints a PERF-WARN line instead of failing.
    private func withTimeout<T: Sendable>(_ limit: Duration, what: String, _ work: @escaping @MainActor () async throws -> T) async throws -> T {
        let started = ContinuousClock.now
        return try await withCheckedThrowingContinuation { continuation in
            let once = Once(continuation)
            Task { @MainActor in
                do {
                    let value = try await work()
                    Self.warnIfSlow(what, since: started)
                    once.finish(.success(value))
                } catch {
                    once.finish(.failure(error))
                }
            }
            Task { @MainActor in
                try? await Task.sleep(for: limit)
                once.finish(.failure(OffscreenWebError.timedOut(what)))
            }
        }
    }
}

/// One job's handle on the loaded page. Valid only inside `withDocument`.
@MainActor
public struct OffscreenPage {
    fileprivate let renderer: OffscreenWebRenderer
    fileprivate let view: WKWebView

    /// Runs `functionBody` as the body of an async function in the page, with `arguments` bound as variables (never
    /// spliced into the script text), and returns its string result.
    public func evaluate(_ functionBody: String, arguments: [String: any Sendable] = [:]) async throws -> String? {
        try await renderer.evaluate(functionBody, arguments: arguments, in: view)
    }

    /// Makes the view exactly this large (the page lays out at this size), so a PDF rect inside it is cropped, not clipped.
    public func resize(to size: CGSize) {
        view.frame = CGRect(x: 0, y: 0, width: max(size.width.rounded(.up), 1), height: max(size.height.rounded(.up), 1))
    }

    /// A one-page vector PDF of `rect` (CSS pixels from the page's top-left; one pixel is one point).
    public func pdf(rect: CGRect) async throws -> Data {
        try await renderer.pdf(rect: rect, in: view)
    }
}

/// Resumes a continuation once, whichever of two racing tasks finishes first.
@MainActor
private final class Once<T: Sendable> {
    private var continuation: CheckedContinuation<T, Error>?

    init(_ continuation: CheckedContinuation<T, Error>) {
        self.continuation = continuation
    }

    func finish(_ result: Result<T, Error>) {
        guard let continuation else { return }
        self.continuation = nil
        continuation.resume(with: result)
    }
}

/// The navigation delegate: lets exactly one navigation through (our own `loadHTMLString`, which is `about:blank`) and
/// cancels every other (links, redirects, `window.open`, forms, frames).
@MainActor
final class NavigationGuard: NSObject, WKNavigationDelegate {
    private var allowOwnLoad = false
    private var pending: CheckedContinuation<Void, Error>?

    func allowNextLoad() {
        allowOwnLoad = true
    }

    func load(_ html: String, in view: WKWebView) async throws {
        try await withCheckedThrowingContinuation { continuation in
            pending = continuation
            view.loadHTMLString(html, baseURL: nil)
        }
    }

    private func finish(_ result: Result<Void, Error>) {
        guard let pending else { return }
        self.pending = nil
        switch result {
        case .success: pending.resume()
        case let .failure(error): pending.resume(throwing: OffscreenWebError.loadFailed(error.localizedDescription))
        }
    }

    func webView(_: WKWebView, decidePolicyFor navigationAction: WKNavigationAction) async -> WKNavigationActionPolicy {
        guard allowOwnLoad, navigationAction.targetFrame?.isMainFrame == true, navigationAction.request.url?.scheme == "about" else {
            return .cancel
        }
        allowOwnLoad = false
        return .allow
    }

    func webView(_: WKWebView, didFinish _: WKNavigation!) {
        finish(.success(()))
    }

    func webView(_: WKWebView, didFail _: WKNavigation!, withError error: Error) {
        finish(.failure(error))
    }

    func webView(_: WKWebView, didFailProvisionalNavigation _: WKNavigation!, withError error: Error) {
        finish(.failure(error))
    }

    func webViewWebContentProcessDidTerminate(_: WKWebView) {
        finish(.failure(OffscreenWebError.loadFailed("the web content process stopped")))
    }
}
