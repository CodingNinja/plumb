import AppKit
import Darwin
import Observation
import PlumbShell
import SwiftUI

// Times the layout of a list page's header off screen, so a fix to it can be measured without recording the whole
// app. See tools/perf/app/README.md.
//
//   HeaderBench [passes] [width] [mode]
//
// mode `rebuild` (pf-10): the Documents title header with its mark key, rebuilt from a new root view on each pass.
// mode `update` (pf-10b, the default): a list page as the app lays it out (title header, mark key, the capsule
// lenses, a lazy list, insets above and below, in a NavigationStack) stays on screen while its counts change, as
// they do while documents arrive during indexing. Each pass is what AppKit then does: SwiftUI updates the graph, the
// hosting view recomputes its size constraints and fitting size, and the window resizes by 40 pt and lays out.
//
// It prints main-thread CPU time per pass (p50, max), which a busy machine does not inflate, and the wall time.

let args = CommandLine.arguments
let passes = args.count > 1 ? Int(args[1]) ?? 40 : 40
let width = args.count > 2 ? Double(args[2]) ?? 900 : 900
let mode = args.count > 3 ? args[3] : "update"

@MainActor func titleHeader(_ i: Int) -> some View {
    ListHeader(title: Text(verbatim: "Documents"), subtitle: Text(verbatim: "\(1000 + i) documents")) {
        Button("Filter") {}
        Button("Sort by") {}
    }
    .markKey(for: .documents)
}

@MainActor @Observable final class Counts {
    var count = 1000
}

let without = Set((ProcessInfo.processInfo.environment["BENCH_WITHOUT"] ?? "").split(separator: ",").map(String.init))

struct ListPage: View {
    let counts: Counts
    @State private var lens = "all"

    private var items: [CategoryItem] {
        let names = ["All", "Architecture", "Decisions", "How-to", "Reference", "Plans", "Notes"]
        return names.enumerated().map { index, name in
            CategoryItem(id: index == 0 ? "all" : name, title: name, symbol: "doc.text", count: counts.count / (index + 1))
        }
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                VStack(alignment: .leading, spacing: 12) {
                    if !without.contains("title") {
                        ListHeader(title: Text(verbatim: "Documents"), subtitle: Text(verbatim: "\(counts.count) documents, 9 need a look")) {
                            Button {} label: { Label("Filter", systemImage: "line.3.horizontal.decrease.circle") }
                            Button {} label: { Label("View options", systemImage: "ellipsis.circle") }
                        }
                    }
                    if !without.contains("lenses") { CategoryBar(items, selection: $lens) }
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 12)
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 8) {
                        ForEach(0..<300, id: \.self) { row in Text(verbatim: "Document \(row) of \(counts.count)") }
                    }
                    .padding(20)
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) { Text(verbatim: "Reading \(counts.count) files").padding(4) }
        }
        .safeAreaInset(edge: .top, spacing: 0) { Color.clear.frame(height: 0) }
        .markKey(for: without.contains("markkey") ? .file(path: "") : .documents)
    }
}

/// CPU time the calling thread has used, in ms.
func threadCPUms() -> Double {
    var t = timespec()
    clock_gettime(CLOCK_THREAD_CPUTIME_ID, &t)
    return Double(t.tv_sec) * 1000 + Double(t.tv_nsec) / 1e6
}

@MainActor func measure(_ body: () -> Void) -> (cpu: Double, wall: Double) {
    let clock = ContinuousClock()
    let cpu0 = threadCPUms()
    let t = clock.measure(body)
    return (threadCPUms() - cpu0, Double(t.components.attoseconds) / 1e15 + Double(t.components.seconds) * 1000)
}

@MainActor func run() {
    _ = NSApplication.shared
    UserDefaults.standard.removeObject(forKey: "markKey.choice")
    UserDefaults.standard.set(0.0, forKey: "markKey.activeSeconds")
    let counts = Counts()
    let host: NSHostingView<AnyView> = mode == "rebuild"
        ? NSHostingView(rootView: AnyView(titleHeader(0)))
        : NSHostingView(rootView: AnyView(ListPage(counts: counts)))
    let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: width, height: 700), styleMask: [.titled, .resizable],
                          backing: .buffered, defer: false)
    window.contentView = host
    host.layoutSubtreeIfNeeded()
    let first = measure { host.layoutSubtreeIfNeeded(); _ = host.fittingSize }
    var cpu: [Double] = []
    var wall: [Double] = []
    for i in 1...passes {
        let t = measure {
            if mode == "rebuild" { host.rootView = AnyView(titleHeader(i)) } else { counts.count += 1 }
            host.layoutSubtreeIfNeeded()
            _ = host.fittingSize
            window.setContentSize(NSSize(width: width + Double(i % 2) * 40, height: 700))
            host.layoutSubtreeIfNeeded()
        }
        cpu.append(t.cpu)
        wall.append(t.wall)
    }
    cpu.sort()
    wall.sort()
    var load = [0.0, 0.0, 0.0]
    getloadavg(&load, 3)
    print(String(format: "%@ pass: CPU p50 %.1f ms, max %.1f ms; wall p50 %.1f ms, max %.1f ms; first %.1f ms CPU; %d passes at %.0f pt; load %.0f on %d cores",
                 mode, cpu[cpu.count / 2], cpu.last ?? 0, wall[wall.count / 2], wall.last ?? 0, first.cpu, passes, width, load[0],
                 ProcessInfo.processInfo.activeProcessorCount))
}

/// `HeaderBench render <folder>`: pictures of the list page's top at four widths, light and dark, to check by eye that
/// a layout change looks the same before and after.
@MainActor func render(to folder: String) {
    _ = NSApplication.shared
    UserDefaults.standard.removeObject(forKey: "markKey.choice")
    UserDefaults.standard.set(0.0, forKey: "markKey.activeSeconds")
    try? FileManager.default.createDirectory(atPath: folder, withIntermediateDirectories: true)
    for width in [1100, 760, 520, 320] {
        for (name, appearanceName) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let size = CGSize(width: CGFloat(width), height: 300)
            let appearance = NSAppearance(named: appearanceName)
            let host = NSHostingView(rootView: ListPage(counts: Counts()).frame(width: size.width, height: size.height)
                .background(Color(nsColor: .windowBackgroundColor)))
            let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled],
                                  backing: .buffered, defer: false)
            window.isReleasedWhenClosed = false
            window.appearance = appearance
            host.appearance = appearance
            host.frame = CGRect(origin: .zero, size: size)
            window.contentView = host
            window.orderFrontRegardless()
            for _ in 0 ..< 20 {
                RunLoop.main.run(until: Date().addingTimeInterval(0.025))
                host.layoutSubtreeIfNeeded()
                host.displayIfNeeded()
            }
            if let rep = host.bitmapImageRepForCachingDisplay(in: host.bounds) {
                host.cacheDisplay(in: host.bounds, to: rep)
                try? rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: "\(folder)/top-\(width).\(name).png"))
            }
            window.close()
        }
    }
}

MainActor.assumeIsolated {
    if args.count > 2, args[1] == "render" { render(to: args[2]) } else { run() }
}
