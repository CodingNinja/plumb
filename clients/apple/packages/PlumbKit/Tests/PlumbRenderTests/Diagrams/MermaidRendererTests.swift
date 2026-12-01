import CoreGraphics
import Foundation
import PDFKit
@testable import PlumbRender
import PlumbDesign
import Testing

/// The Mermaid pipeline end to end on the real offscreen web view (APP_DESIGN §10.3, V13). `@MainActor` tests under
/// swift-testing do pump the main run loop WebKit needs (decisions/m6b-13-mermaid-pdf.md).
@Suite("Mermaid renderer", .serialized)
@MainActor
struct MermaidRendererTests {
    let cacheDirectory = DiagramFixtures.temporaryDirectory()

    func renderer() -> MermaidRenderer {
        MermaidRenderer(cache: FileDiagramCache(directory: cacheDirectory))
    }

    @Test func bundledMermaidIsThePinnedRelease() throws {
        let script = try MermaidRenderer.bundledText("mermaid.min", "js")
        #expect(DiagramFixtures.sha256Hex(Data(script.utf8)) == "336df803d87a38b70a01e736e666c8f7601d2ce42f5e47c8fafe5d721074b9a3")
        #expect(MermaidRenderer.mermaidVersion == "12.3.0")
        #expect(script.contains("12.3.0"))
    }

    @Test(arguments: [DSCSS.Variant.light, .dark])
    func demoDiagramIsOneVectorPage(variant: DSCSS.Variant) async throws {
        let source = try DiagramFixtures.demoDiagram()
        let theme = MermaidTheme(variant: variant)
        let diagram = try await renderer().render(source: source, theme: theme)

        #expect(diagram.fromCache == false)
        #expect(MermaidRenderer.pageCount(of: diagram.pdf) == 1)
        #expect(String(decoding: diagram.pdf.prefix(5), as: UTF8.self) == "%PDF-")

        // The page box is the SVG's box: measure the SVG again in the same page and compare.
        let box = try await Self.svgBox(of: source, theme: theme)
        #expect(abs(diagram.size.width - box.width) < 1)
        #expect(abs(diagram.size.height - box.height) < 1)
        #expect(diagram.size.width > 100 && diagram.size.height > 20)

        // Vector: no raster image XObject anywhere on the page.
        #expect(!PDFInspection.xObjectSubtypes(of: diagram.pdf).contains("Image"))

        // Text: the node labels are real text, extractable.
        let text = PDFDocument(data: diagram.pdf)?.string ?? ""
        for label in DiagramFixtures.demoLabels {
            #expect(text.contains(label), "PDF text lacks \(label): \(text)")
        }
    }

    @Test func lightAndDarkAreDifferentPDFsWithDifferentKeys() async throws {
        let source = try DiagramFixtures.demoDiagram()
        let renderer = renderer()
        let light = try await renderer.render(source: source, theme: MermaidTheme(variant: .light))
        let dark = try await renderer.render(source: source, theme: MermaidTheme(variant: .dark))
        #expect(light.cacheKey != dark.cacheKey)
        #expect(light.pdf != dark.pdf)
    }

    @Test func secondRenderIsACacheHit() async throws {
        let source = try DiagramFixtures.demoDiagram()
        let theme = MermaidTheme(variant: .light)
        let web = OffscreenWebRenderer.shared
        let renderer = renderer()
        let first = try await renderer.render(source: source, theme: theme)
        let loadsAfterFirst = web.loadCount
        let second = try await renderer.render(source: source, theme: theme)
        #expect(first.fromCache == false)
        #expect(second.fromCache == true)
        #expect(second.pdf == first.pdf)
        #expect(second.size == first.size)
        #expect(web.loadCount == loadsAfterFirst)

        // A new renderer over the same directory (a new launch) hits the file the first one wrote.
        let afterRelaunch = try await self.renderer().render(source: source, theme: theme)
        #expect(afterRelaunch.fromCache == true)
        #expect(afterRelaunch.cacheKey == first.cacheKey)
    }

    @Test func cacheKeyCoversSourceThemeAndVersion() {
        let light = MermaidTheme(variant: .light)
        let key = MermaidRenderer.cacheKey(source: "flowchart LR\nA-->B", theme: light)
        #expect(key.count == 64)
        #expect(key == MermaidRenderer.cacheKey(source: "flowchart LR\nA-->B", theme: light))
        #expect(key != MermaidRenderer.cacheKey(source: "flowchart LR\nA-->C", theme: light))
        #expect(key != MermaidRenderer.cacheKey(source: "flowchart LR\nA-->B", theme: MermaidTheme(variant: .dark)))
        #expect(DiagramCacheKey.make(source: "a", theme: "t", rendererVersion: "1") != DiagramCacheKey.make(source: "a", theme: "t", rendererVersion: "2"))
        #expect(DiagramCacheKey.make(source: "ab", theme: "c", rendererVersion: "1") != DiagramCacheKey.make(source: "a", theme: "bc", rendererVersion: "1"))
    }

    @Test func cacheLivesInTheUsersCachesDirectoryNotInARepository() {
        let standard = FileDiagramCache.standard().directory.path
        let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?.path ?? ""
        #expect(standard.hasPrefix(caches))
        #expect(!standard.contains("/.git"))
    }

    @Test func parseFailureThrowsMermaidsMessageAndRendererRecovers() async throws {
        let renderer = renderer()
        let theme = MermaidTheme(variant: .light)
        var thrown: MermaidError?
        do {
            _ = try await renderer.render(source: "flowchart LR\n  A --> ((", theme: theme)
        } catch let error as MermaidError {
            thrown = error
        }
        guard case let .invalidDiagram(message) = thrown else {
            Issue.record("expected an invalidDiagram error, got \(String(describing: thrown))")
            return
        }
        #expect(!message.isEmpty)
        #expect(!message.contains("\n"))

        let good = try await renderer.render(source: try DiagramFixtures.demoDiagram(), theme: theme)
        #expect(MermaidRenderer.pageCount(of: good.pdf) == 1)
    }

    @Test func nothingReachesTheNetwork() async throws {
        let listener = try HitCounter()
        let url = "http://127.0.0.1:\(listener.port)/x.png"

        // Sanity: the listener does count a real connection, so zero below means something.
        _ = try? await URLSession.shared.data(from: URL(string: url)!)
        _ = await waitUntil("the listener counts the probe") { listener.hits >= 1 }
        #expect(listener.hits >= 1)
        let baseline = listener.hits

        // Raw page: an image, a fetch and a stylesheet pointing at the listener.
        let html = "<!doctype html><html><head><link rel=\"stylesheet\" href=\"\(url)\"></head><body><img src=\"\(url)\"></body></html>"
        let document = OffscreenDocument(key: "network-probe", html: html, scripts: { [] })
        let fetched = try await OffscreenWebRenderer.shared.withDocument(document) { page in
            try await page.evaluate("try { await fetch(url); return 'fetched'; } catch (e) { return 'blocked'; }", arguments: ["url": url])
        }
        #expect(fetched == "blocked")

        // A diagram whose label embeds the image, and whose click and link point there.
        let source = "flowchart LR\n  A[\"<img src='\(url)'>\"] --> B[\"B\"]\n  click B href \"\(url)\""
        _ = try? await renderer().render(source: source, theme: MermaidTheme(variant: .light))
        try await Task.sleep(for: .milliseconds(500))
        #expect(listener.hits == baseline)
    }

    @Test func navigationsAreCancelled() async throws {
        let html = "<!doctype html><html><body>stay</body></html>"
        let document = OffscreenDocument(key: "navigation-probe", html: html, scripts: { [] })
        let result = try await OffscreenWebRenderer.shared.withDocument(document) { page in
            try await page.evaluate("""
            location.href = 'about:blank#other';
            window.location.assign('data:text/html,<p>other</p>');
            await new Promise(done => setTimeout(done, 300));
            return document.body.textContent;
            """)
        }
        #expect(result == "stay")
    }

    /// The SVG box as the page measures it, with the same call the renderer makes.
    static func svgBox(of source: String, theme: MermaidTheme) async throws -> CGSize {
        let css = DSCSS.variables(for: theme.variant)
        let config = theme.configJSON
        let reply = try await OffscreenWebRenderer.shared.withDocument(MermaidRenderer.document) { page in
            try await page.evaluate("return await window.plumbMermaid.render(source, css, config);", arguments: ["source": source, "css": css, "config": config])
        }
        let text = try #require(reply)
        let object = try #require(JSONSerialization.jsonObject(with: Data(text.utf8)) as? [String: Any])
        let width = try #require(object["width"] as? Double)
        let height = try #require(object["height"] as? Double)
        return CGSize(width: width, height: height)
    }
}
