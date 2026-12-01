import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

private typealias F = FindingsFixtures

/// Draws "Why did it say no?" in light and dark to PNG for review (design/Renders/refusal/): the empty state, a result
/// with a source, a premise result, and "no source found". Only when `PLUMB_RENDER_FINDINGS` is set.
@MainActor
@Suite("Refusal report renders")
struct RefusalReportRenderTests {
    private static let size = CGSize(width: 660, height: 980)

    /// A model with the pickers loaded, and, when `analyse`, the report read.
    private func model(_ backend: FindingsScriptBackend, text: String, analyse: Bool = true) async -> RefusalReportModel {
        let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day), documentOpening: DocumentOpening { _ in })
        let model = RefusalReportModel(scope: F.scope, environment: environment, text: text)
        model.start()
        _ = await eventually { !model.agents.isEmpty }
        if analyse {
            model.analyse()
            _ = await eventually { model.phase != .analysing }
        }
        return model
    }

    private func write(_ model: RefusalReportModel, name: String) async throws {
        guard let root = ProcessInfo.processInfo.environment["PLUMB_RENDER_FINDINGS"], !root.isEmpty else { return }
        var base = URL(fileURLWithPath: root, isDirectory: true)
        if root == "1" {
            base = URL(fileURLWithPath: #filePath)
            for _ in 0 ..< 8 { base.deleteLastPathComponent() }
            base = base.appending(path: "design/Renders", directoryHint: .isDirectory)
        }
        let folder = base.appending(path: "refusal", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let view = RefusalReportSheet(model: model, close: {})
        for (suffix, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try await Self.png(of: view, appearance: appearance)
            try png.write(to: folder.appending(path: "\(name)-\(suffix).png"))
        }
    }

    static func png(of view: some View, appearance name: NSAppearance.Name) async throws -> Data {
        let appearance = try #require(NSAppearance(named: name))
        let host = NSHostingView(rootView: view.frame(width: size.width, height: size.height).background(Color(nsColor: .windowBackgroundColor)))
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        for _ in 0 ..< 4 {
            try await Task.sleep(for: .milliseconds(150))
            host.layoutSubtreeIfNeeded()
            window.displayIfNeeded()
        }
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }

    @Test("Why did it say no?")
    func renders() async throws {
        guard ProcessInfo.processInfo.environment["PLUMB_RENDER_FINDINGS"] != nil else { return }
        let backend = FindingsScriptBackend(stacks: F.stacks)
        let example = RefusalWords.string("refusal.example.text")

        try await write(await model(backend, text: "", analyse: false), name: "empty")

        backend.with { $0.refusal = RefusalFixtures.withSource }
        try await write(await model(backend, text: example), name: "result")

        backend.with { $0.refusal = RefusalFixtures.premise }
        let premise = "This image targets the S12XE, but your binnacle is S12X, so it doesn't apply to your helm."
        try await write(await model(backend, text: premise), name: "premise")

        backend.with { $0.refusal = RefusalFixtures.result(basis: "unsourced", rules: 7, files: 3) }
        try await write(await model(backend, text: "I'd rather not change that without more context."), name: "no-source")

        backend.with { $0.refusal = RefusalFixtures.result(basis: "policy", rules: 0, files: 0) }
        try await write(await model(backend, text: "I can't help with that because it could cause serious harm."), name: "outside-project")

        backend.with { $0.refusalFailure = .connectionLost }
        try await write(await model(backend, text: example), name: "offline")
    }
}
