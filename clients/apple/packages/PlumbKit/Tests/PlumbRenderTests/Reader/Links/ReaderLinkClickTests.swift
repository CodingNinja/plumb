import AppKit
import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

@Suite("Reader link actions")
struct ReaderLinkActionTests {
    private func link(_ resolution: LinkResolution, raw: String = "x", kind: LinkTarget.Kind = .link) -> LinkTarget {
        LinkTarget(kind: kind, rawTarget: raw, resolution: resolution)
    }

    private func action(_ link: LinkTarget, in doc: String? = "d_here") -> ReaderLinkAction {
        ReaderLinkAction.resolve(link, currentDocUID: doc)
    }

    @Test func aResolvedDocumentLinkOpensThatDocumentAtItsAnchor() {
        #expect(action(link(LinkResolution(status: .ok, docUID: "d_2", path: "docs/b.md", anchor: "intro"))) == .openDocument(docUID: "d_2", anchor: "intro"))
        #expect(action(link(LinkResolution(status: .ok, docUID: "d_2", path: "docs/b.md"))) == .openDocument(docUID: "d_2", anchor: nil))
        #expect(action(link(LinkResolution(status: .okNotCheckedOut, docUID: "d_2"), kind: .wikilink)) == .openDocument(docUID: "d_2", anchor: nil))
    }

    @Test func aLinkWithinTheOpenDocumentScrollsInsteadOfOpening() {
        #expect(action(link(LinkResolution(status: .ok, docUID: "d_here", anchor: "timing"))) == .goToAnchor("timing"))
        #expect(action(link(LinkResolution(status: .ok, anchor: "timing"), raw: "#timing")) == .goToAnchor("timing"))
        #expect(action(link(LinkResolution(status: .ok, docUID: "d_here"))) == .none)
    }

    @Test func aSourceFileOrSymbolOpensInTheEditor() {
        #expect(action(link(LinkResolution(status: .ok, path: "src/a.swift", line: 40), raw: "src/a.swift")) == .openSource(path: "src/a.swift", line: 40, symbol: nil))
        #expect(action(link(LinkResolution(status: .ok, path: "src/a.swift", symbol: "TrimGovernor"), kind: .codeMention)) == .openSource(path: "src/a.swift", line: nil, symbol: "TrimGovernor"))
        #expect(action(link(LinkResolution(status: .ok, path: "common"), raw: "common", kind: .codeMention)) == .openSource(path: "common", line: nil, symbol: nil), "a directory")
        #expect(action(link(LinkResolution(status: .ok, symbol: "Orphan"), kind: .codeMention)) == .none, "a symbol with no file has nowhere to open")
    }

    @Test func anExternalAddressOpensInTheBrowser() throws {
        let web = try #require(URL(string: "https://example.com/a?b=1"))
        #expect(action(link(LinkResolution(status: .externalUnchecked, url: web.absoluteString))) == .openExternal(web))
        #expect(action(link(LinkResolution(status: .externalUnchecked), raw: web.absoluteString)) == .openExternal(web), "the written target when the index gave no address")
        let mail = try #require(URL(string: "mailto:a@example.com"))
        #expect(action(link(LinkResolution(status: .externalUnchecked, url: mail.absoluteString))) == .openExternal(mail))
        #expect(action(link(LinkResolution(status: .externalUnchecked, url: "x-man-page://ls"))) == .none, "another app's scheme is not launched")
        #expect(action(link(LinkResolution(status: .externalUnchecked), raw: "")) == .none)
    }

    @Test func aBrokenReferenceOpensNothingAndSaysWhy() {
        let cases: [(LinkResolution, String)] = [
            (LinkResolution(status: .missingFile, path: "common/README.md"), "common/README.md"),
            (LinkResolution(status: .missingAnchor, docUID: "d_2", path: "b.md", anchor: "gone"), "gone"),
            (LinkResolution(status: .missingSymbol, symbol: "Gone"), "Gone"),
            (LinkResolution(status: .renamed, path: "old.md", renamedTo: "new.md"), "new.md"),
            (LinkResolution(status: .caseMismatch, docUID: "d_2", path: "Readme.md"), "Readme.md"),
            (LinkResolution(status: .ambiguous, candidates: ["a.md", "b.md"]), "More than one"),
        ]
        for (resolution, fragment) in cases {
            let result = action(link(resolution))
            guard case let .unavailable(reason) = result else { Issue.record("expected unavailable for \(resolution.status.rawValue), got \(result)"); continue }
            #expect(reason.contains(fragment), "\(reason)")
            #expect(!result.navigates)
            #expect(!reason.hasPrefix("link."), "the catalog has the string: \(reason)")
        }
        #expect(action(link(LinkResolution(status: .missingFile), raw: "")).unavailableReason == "Broken link: there is no such file.")
        #expect(action(link(LinkResolution(status: .outsideRepo, path: "../x"))).unavailableReason == "This link points outside the repository.")
    }

    @Test func aFootnoteMarkerScrollsToItsText() {
        #expect(action(link(LinkResolution(status: .ok, anchor: "b_note"), raw: "[^note]")) == .goToBlock("b_note"))
        #expect(action(link(LinkResolution(status: .ok), raw: "[^note]")) == .none)
    }

    @Test func imagesAreNotFollowed() {
        #expect(action(link(LinkResolution(status: .ok, path: "a.png"), kind: .image)) == .none)
    }

    @Test func copyTextIsTheAddressOrThePath() throws {
        let web = try #require(URL(string: "https://example.com/a"))
        let external = link(LinkResolution(status: .externalUnchecked, url: web.absoluteString))
        #expect(ReaderLinkAction.openExternal(web).copyText(for: external) == "https://example.com/a")
        let source = link(LinkResolution(status: .ok, path: "src/a.swift", line: 9))
        #expect(action(source).copyText(for: source) == "src/a.swift:9")
        let document = link(LinkResolution(status: .ok, docUID: "d_2", path: "docs/b.md", anchor: "intro"))
        #expect(action(document).copyText(for: document) == "docs/b.md#intro")
    }
}

@Suite("Reader link clicks")
@MainActor
struct ReaderLinkClickTests {
    private func installed() async throws -> (TextKitHarness, ReaderSession) {
        let session = try ReaderSession(
            backend: FixtureReaderBackend(), renderer: LinkingRenderBuilder(), positions: MemoryReadingPositionStore(),
            clock: FakeReaderClock(), context: .standard, aiAvailable: true
        )
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        await session.settled()
        let harness = TextKitHarness(size: CGSize(width: 900, height: 600))
        try harness.install(#require(session.document))
        harness.window.orderFront(nil)
        return (harness, session)
    }

    private func point(in harness: TextKitHarness, of text: String, offset: Int = 2) throws -> NSPoint {
        let range = harness.range(of: text)
        let view = harness.reader.nsTextView
        let rect = try #require(harness.reader.viewRect(of: NSRange(location: range.location + offset, length: 1)))
        _ = view
        return NSPoint(x: rect.midX, y: rect.midY)
    }

    @Test func clickingEachKindOfLinkHandsTheRightActionToTheHost() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        var clicks: [ReaderLinkClick] = []
        harness.reader.onLinkActivated = { clicks.append($0) }

        #expect(try harness.reader.activateLink(atViewPoint: point(in: harness, of: "the governor")))
        #expect(try harness.reader.activateLink(atViewPoint: point(in: harness, of: "the control doc"), modifiers: .command))
        #expect(clicks.map(\.action) == [
            .openSource(path: LinkingRenderBuilder.codePath, line: nil, symbol: nil),
            .openDocument(docUID: DemoDocs.trimControl, anchor: nil),
        ])
        #expect(clicks[1].modifiers == .command)
        #expect(harness.reader.activateLink(atViewPoint: NSPoint(x: 450, y: 590)) == false, "plain text is an ordinary click")
        #expect(clicks.count == 2)
    }

    @Test func aFootnoteMarkerScrollsWithinTheDocumentAndTellsNoOne() async throws {
        let (harness, session) = try await installed()
        defer { harness.close() }
        var clicks = 0
        harness.reader.onLinkActivated = { _ in clicks += 1 }
        let document = try #require(session.document)
        let click = ReaderLinkClick(
            link: LinkTarget(kind: .link, rawTarget: "[^1]", resolution: LinkResolution(status: .ok, anchor: document.blocks[4].id)),
            action: .goToBlock(document.blocks[4].id)
        )
        #expect(harness.reader.activate(click))
        #expect(clicks == 0)
    }

    @Test func aBrokenLinkShowsItsReasonAndOpensNothing() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        var clicks = 0
        harness.reader.onLinkActivated = { _ in clicks += 1 }
        let range = harness.range(of: "the governor")
        let broken = ReaderLinkClick(
            link: LinkTarget(kind: .link, rawTarget: "gone.md", resolution: LinkResolution(status: .missingFile, path: "gone.md")),
            action: .unavailable(reason: "Broken link: no file at gone.md.")
        )
        #expect(harness.reader.activate(broken, over: range.location ..< range.location + range.length))
        #expect(harness.reader.isPopoverShown(id: ReaderTextView.linkNoticeID))
        #expect(clicks == 0)
        harness.reader.closeAllPopovers()
    }

    @Test func theMenuOffersOpenAndCopyLinkOnALinkOnly() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        let document = try #require(harness.reader.document)
        let range = harness.range(of: "the control doc")
        let hit = try #require(PeekHit.at(renderedOffset: range.location + 2, in: document))
        let items = harness.reader.linkMenuItems(for: hit)
        #expect(items.map(\.title) == ["Open Link", "Open Link in New Tab", "Open Link in New Window", "Copy Link"])
        #expect(items.map { $0.isEnabled } == [true, true, true, true])
        var clicks: [ReaderLinkClick] = []
        harness.reader.onLinkActivated = { clicks.append($0) }
        _ = items[1].target?.perform(items[1].action, with: items[1])
        _ = items[2].target?.perform(items[2].action, with: items[2])
        #expect(clicks.map(\.modifiers) == [.command, .option], "New Tab is a command-click, New Window an option-click")
        _ = items[3].target?.perform(items[3].action, with: items[3])
        #expect(NSPasteboard.general.string(forType: .string) == "docs/control.md")

        let plain = try #require(PeekHit.at(renderedOffset: harness.range(of: "the governor").location, in: document))
        #expect(harness.reader.linkMenuItems(for: plain).map(\.title) == ["Open Link", "Copy Link"])
    }

    @Test func linksInViewGetTooltipsAndPointingHandRects() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        let visible = harness.reader.scrollView.contentView.bounds.intersection(harness.reader.nsTextView.bounds)
        let segments = harness.reader.linkSegments(in: visible)
        #expect(segments.count >= 3, "the code mention, the document link and the footnote marker")
        harness.reader.resetLinkAffordances()
        #expect(harness.reader.linkTips.contains("docs/control.md"))
        #expect(harness.reader.linkTips.contains(LinkingRenderBuilder.codePath))
    }

    @Test func tabStepsThroughTheLinksAndReturnFollowsTheFocusedOne() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        var clicks: [ReaderLinkClick] = []
        harness.reader.onLinkActivated = { clicks.append($0) }
        let reader = harness.reader
        #expect(reader.activateFocusedLink() == false, "nothing is focused yet")
        #expect(reader.moveLinkFocus(forward: true))
        let first = try #require(reader.focusedLink)
        #expect(first.target.kind == .codeMention)
        #expect(reader.moveLinkFocus(forward: true))
        #expect(reader.focusedLink?.target.rawTarget == "control.md")
        #expect(reader.moveLinkFocus(forward: false))
        #expect(reader.focusedLink?.range == first.range)
        #expect(reader.activateFocusedLink(modifiers: .command))
        #expect(clicks.map(\.modifiers) == [.command])
        #expect(clicks.first?.action == .openSource(path: LinkingRenderBuilder.codePath, line: nil, symbol: nil))
        // Past the last link Tab leaves the text.
        while reader.moveLinkFocus(forward: true) {}
        #expect(reader.focusedLink == nil)
        #expect(reader.moveLinkFocus(forward: false) == true || reader.focusedLink == nil)
    }

    @Test func hoveringALinkTintsItAndLeavingClearsIt() async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        let reader = harness.reader
        try reader.updateHoveredLink(atViewPoint: point(in: harness, of: "the control doc"))
        #expect(reader.hoveredLink?.target.rawTarget == "control.md")
        reader.updateHoveredLink(atViewPoint: NSPoint(x: 450, y: 590))
        #expect(reader.hoveredLink == nil)
        reader.drawLinkHighlights(in: reader.nsTextView.bounds)
    }

    /// Quality bar section 8: the link affordances rendered to PNG, light and dark, for review. Writes only when
    /// `PLUMB_RENDER_DIR` names a folder (design/Renders/reader-links/ by hand); otherwise it only checks the draw runs.
    @Test(arguments: [NSAppearance.Name.aqua, .darkAqua])
    func hoverAndFocusRenderInLightAndDark(name: NSAppearance.Name) async throws {
        let (harness, _) = try await installed()
        defer { harness.close() }
        let appearance = try #require(NSAppearance(named: name))
        harness.window.appearance = appearance
        harness.reader.appearance = appearance
        let reader = harness.reader
        try reader.updateHoveredLink(atViewPoint: point(in: harness, of: "the control doc"))
        _ = reader.moveLinkFocus(forward: true)
        harness.settle()
        let view = reader.nsTextView
        guard let bitmap = view.bitmapImageRepForCachingDisplay(in: view.visibleRect) else { Issue.record("no bitmap"); return }
        view.cacheDisplay(in: view.visibleRect, to: bitmap)
        #expect(bitmap.pixelsWide > 0)
        if let directory = ProcessInfo.processInfo.environment["PLUMB_RENDER_DIR"], let png = bitmap.representation(using: .png, properties: [:]) {
            try FileManager.default.createDirectory(atPath: directory, withIntermediateDirectories: true)
            try png.write(to: URL(fileURLWithPath: directory).appendingPathComponent("reader-links-\(name == .aqua ? "light" : "dark").png"))
        }
    }
}
