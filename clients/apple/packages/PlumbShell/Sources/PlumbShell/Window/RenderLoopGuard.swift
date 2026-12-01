import Foundation
import os

/// Tells a screen that redraws itself in a loop from one that is only slow. A view calls `RenderLoopGuard.note("name")`
/// at the top of its body; when the same body runs more than `limit` times inside one second, the app writes one line to
/// its log (Console, subsystem app.plumb.shell, category render-loop) naming the view and the rate. Nothing is shown to
/// the person and nothing is changed: it only makes the next beachball diagnosable without a second process sample.
@MainActor
enum RenderLoopGuard {
    static let limit = 40
    private static let log = Logger(subsystem: "app.plumb.shell", category: "render-loop")
    private static var windows: [String: (start: ContinuousClock.Instant, count: Int)] = [:]

    static func note(_ name: String) {
        let now = ContinuousClock.now
        var window = windows[name] ?? (now, 0)
        if now - window.start >= .seconds(1) { window = (now, 0) }
        window.count += 1
        windows[name] = window
        if window.count == limit {
            log.fault("\(name, privacy: .public) body ran \(limit) times within one second: the screen is redrawing itself in a loop")
        }
    }
}
