import CoreGraphics
import Foundation
// Prints the on-screen layer-0 windows of one process: "<window id> <width> <height> <x> <y>".
let pid = Int32(CommandLine.arguments[1])!
let list = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] ?? []
for w in list where (w[kCGWindowOwnerPID as String] as? Int32) == pid {
    guard (w[kCGWindowLayer as String] as? Int) == 0 else { continue }
    let b = w[kCGWindowBounds as String] as? [String: Double] ?? [:]
    let on = (w[kCGWindowIsOnscreen as String] as? Bool) ?? false
    guard (b["Width"] ?? 0) > 300, (b["Height"] ?? 0) > 200 else { continue }
    print(w[kCGWindowNumber as String] as? Int ?? 0, Int(b["Width"] ?? 0), Int(b["Height"] ?? 0), Int(b["X"] ?? 0), Int(b["Y"] ?? 0), on ? "onscreen" : "offscreen")
}
