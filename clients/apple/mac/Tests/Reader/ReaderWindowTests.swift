import Foundation
import PlumbClient
import PlumbRender
import PlumbShell
import Testing
@testable import Plumb

@Suite("Reader window: routes and launch options")
struct DocumentRouteTests {
    @Test func aRouteSurvivesCoding() throws {
        let route = DocumentRoute(repoID: "r1", docUID: "d_1", path: "docs/a.md", anchor: "intro", commit: "abc1234", intent: .verify)
        let data = try JSONEncoder().encode(route)
        #expect(try JSONDecoder().decode(DocumentRoute.self, from: data) == route)
    }

    @Test func aRouteWithoutOptionalPartsCodesToo() throws {
        let route = DocumentRoute(docUID: "d_1")
        let data = try JSONEncoder().encode(route)
        let decoded = try JSONDecoder().decode(DocumentRoute.self, from: data)
        #expect(decoded == route)
        #expect(decoded.repoID == nil)
        #expect(decoded.intent == .open)
    }

    @Test func aRouteWithEvidenceSurvivesCoding() throws {
        let evidence = EvidenceTarget(findingID: "f_1", lineStart: 12, lineEnd: 14)
        let route = DocumentRoute(repoID: "r1", docUID: "d_1", path: "docs/a.md", evidence: evidence)
        let data = try JSONEncoder().encode(route)
        let decoded = try JSONDecoder().decode(DocumentRoute.self, from: data)
        #expect(decoded == route)
        #expect(decoded.evidence == evidence, "== ignores the evidence, so the coded value is checked as well")
    }

    @Test func aRouteSavedBeforeEvidenceStillDecodes() throws {
        let old = Data(#"{"repoID":"r1","docUID":"d_1","path":"docs/a.md","anchor":"intro","intent":"open"}"#.utf8)
        let decoded = try JSONDecoder().decode(DocumentRoute.self, from: old)
        #expect(decoded == DocumentRoute(repoID: "r1", docUID: "d_1", path: "docs/a.md", anchor: "intro"))
        #expect(decoded.evidence == nil)
    }

    @Test func theEvidenceIsNotPartOfTheRoutesIdentity() {
        let plain = DocumentRoute(repoID: "r1", docUID: "d_1")
        let first = DocumentRoute(repoID: "r1", docUID: "d_1", evidence: EvidenceTarget(lineStart: 3))
        let second = DocumentRoute(repoID: "r1", docUID: "d_1", evidence: EvidenceTarget(lineStart: 9))
        #expect(plain == first && first == second, "one window per document: a second finding focuses it")
        #expect(Set([plain, first, second]).count == 1)
        #expect(plain != DocumentRoute(repoID: "r1", docUID: "d_1", anchor: "x"), "an anchor still makes another route")
    }

    @Test func aShellOpenRequestCarriesItsEvidenceIntoTheRoute() {
        let evidence = EvidenceTarget(findingID: "f_1", lineStart: 5)
        let route = DocumentRoute(DocumentOpening.Request(repoID: "r1", docUID: "d_9", path: "README.md", evidence: evidence))
        #expect(route.evidence == evidence)
        #expect(DocumentRoute(DocumentOpening.Request(repoID: "r1", docUID: "d_9", path: "README.md")).evidence == nil)
    }

    @Test func aShellOpenRequestBecomesARoute() {
        let request = DocumentOpening.Request(repoID: "r1", docUID: "d_9", path: "README.md", anchor: "setup", intent: .verify)
        let route = DocumentRoute(request)
        #expect(route == DocumentRoute(repoID: "r1", docUID: "d_9", path: "README.md", anchor: "setup", intent: .verify))
        #expect(route.namesDocument)
    }

    @Test func aDocumentLinkNamesTheRoute() throws {
        let url = try #require(URL(string: "plumb://repo/r1/doc/d_9#setup"))
        #expect(DocumentRoute(url: url) == DocumentRoute(repoID: "r1", docUID: "d_9", anchor: "setup"))
        #expect(try DocumentRoute(url: #require(URL(string: "plumb://repo/r1"))) == nil)
    }

    @Test func launchValuesAreLinksUIDsOrPaths() {
        #expect(DocumentRoute(launchValue: "plumb://repo/r1/doc/d_9") == DocumentRoute(repoID: "r1", docUID: "d_9"))
        #expect(DocumentRoute(launchValue: "d_ecd22d444b33") == DocumentRoute(docUID: "d_ecd22d444b33"))
        #expect(DocumentRoute(launchValue: "docs/architecture.md") == DocumentRoute(path: "docs/architecture.md"))
        #expect(DocumentRoute(launchValue: "  ") == nil)
        #expect(DocumentRoute(launchValue: "plumb://proposal/p1") == nil)
    }

    @Test func launchArgumentsAreParsed() {
        let options = ReaderLaunchOptions.parse(arguments: [
            "Plumb", "-PlumbSocket", "/tmp/x.sock", "-PlumbFixedClock", "2026-11-25T09:00:00Z", "-PlumbOpenDoc", "d_1",
        ])
        #expect(options.shell.socketPath == "/tmp/x.sock")
        #expect(options.shell.fixedClockInstant == ISO8601DateFormatter().date(from: "2026-11-25T09:00:00Z"))
        #expect(options.openDoc == DocumentRoute(docUID: "d_1"))
        #expect(ReaderLaunchOptions.parse(arguments: ["Plumb"]).openDoc == nil)
        #expect(ReaderLaunchOptions.parse(arguments: ["Plumb", "-PlumbOpenDoc"]).openDoc == nil)
    }

    @Test func theClientDeclaresTheReaderCapabilities() {
        let configuration = ReaderAppModel.configuration(for: ShellLaunchOptions(socketPath: "/tmp/x.sock"))
        #expect(Set(configuration.capabilities) == [.localFiles, .openInEditor, .renderMermaid])
        #expect(configuration.endpoint == .unix(path: "/tmp/x.sock"))
    }
}

@Suite("Reader window: command enablement")
struct ReaderCommandStateTests {
    private func state(
        _ readerState: ReaderState = .loaded, mode: ReaderMode = .rendered, document: Bool = true, archival: Bool = false,
        ai: Bool = true, successor: Bool = false, pins: Int = 2
    ) -> ReaderCommandState {
        ReaderCommandState(
            readerState: readerState, mode: mode, availableModes: readerState == .tooLarge ? [.source] : ReaderMode.allCases,
            archival: archival, aiAvailable: ai, hasSuccessor: successor, canIncreaseTextSize: true, canDecreaseTextSize: true,
            isDefaultTextSize: false, pinCount: pins, hasDocument: document
        )
    }

    private func enabled(_ id: String, _ state: ReaderCommandState) -> Bool {
        ReaderCommands.isEnabled(id, state)
    }

    @Test func aLoadedRenderedDocumentEnablesTheReaderCommands() {
        let loaded = state()
        for id in ReaderCommands.ids where id != "document.goToSuccessor" {
            #expect(enabled(id, loaded), "\(id)")
        }
        #expect(!enabled("document.goToSuccessor", loaded))
    }

    @Test func nothingActsBeforeADocumentIsOpen() {
        let idle = state(.idle, document: false, pins: 0)
        for id in ReaderCommands.ids where id != "document.verify" {
            #expect(!enabled(id, idle), "\(id)")
        }
    }

    @Test func verifyStartsOnlyForALoadedDocumentAtTheHeadAndOtherwiseSaysWhy() {
        #expect(state().canVerify)
        #expect(state().verifyBlocker == nil)
        #expect(!state(.loading).canVerify)
        #expect(state(.loading).verifyBlocker == .stillReading)
        #expect(state(archival: true).verifyBlocker == .pastVersion)
        #expect(state(.tooLarge, document: false).verifyBlocker == .tooLarge)
        #expect(state(.emptyFile).verifyBlocker == .emptyFile)
        #expect(state(.idle, document: false, pins: 0).verifyBlocker == .notWatched)
        // The command itself is always on in a reader window: choosing it never does nothing.
        #expect(enabled("document.verify", state(.loading)))
    }

    @Test func theTextCommandsActOnlyInRenderedMode() {
        for mode in [ReaderMode.source, .changesSinceVerified] {
            let other = state(mode: mode)
            for id in [
                "view.reader.claimsLens",
                "view.reader.wrapCode",
                "view.zoomIn",
                "view.zoomOut",
                "view.actualSize",
                "reader.nextPin",
                "reader.previousPin"
            ] {
                #expect(!enabled(id, other), "\(id) in \(mode)")
            }
            #expect(enabled("view.reader.rendered", other))
        }
    }

    @Test func pinsNeedPins() {
        #expect(!enabled("reader.nextPin", state(pins: 0)))
        #expect(enabled("reader.previousPin", state(pins: 1)))
    }

    @Test func aFileOverTwoMegabytesIsSourceOnly() {
        let large = state(.tooLarge, mode: .source, document: false, pins: 0)
        #expect(enabled("view.reader.source", large))
        #expect(!enabled("view.reader.rendered", large))
        #expect(!enabled("view.reader.changes", large))
        #expect(enabled("document.openInEditor", large))
    }

    @Test func textSizeStopsAtItsLimits() {
        var atMax = state()
        atMax.canIncreaseTextSize = false
        #expect(!enabled("view.zoomIn", atMax))
        #expect(enabled("view.zoomOut", atMax))
        var atDefault = state()
        atDefault.isDefaultTextSize = true
        #expect(!enabled("view.actualSize", atDefault))
    }

    @Test func goToSuccessorNeedsASuccessor() {
        #expect(enabled("document.goToSuccessor", state(successor: true)))
    }

    @Test func everyCommandIdIsInTheShellRegistryWithAChordOrNone() {
        for id in ReaderCommands.ids {
            #expect(ShellCommandRegistry.entry(id) != nil, "\(id)")
        }
        #expect(ShellCommandRegistry.entry("document.verify")?.chord?.display == "⇧⌘V")
        #expect(ShellCommandRegistry.entry("document.showImplementation")?.chord?.display == "⌃⌘J")
        #expect(ShellCommandRegistry.entry("file.openInNewWindow")?.chord?.display == "⌥⌘O")
    }
}

@Suite("Reader window: strings")
struct ReaderTextTests {
    /// Every key the chrome asks for has a value in Reader.xcstrings (a missing one shows the key itself).
    @Test func theChromeKeysAreInTheCatalog() {
        let keys = [
            "window.title", "toolbar.mode", "toolbar.implementation", "toolbar.implementation.help", "toolbar.open", "toolbar.open.help",
            "toolbar.back", "toolbar.back.help", "toolbar.forward", "toolbar.forward.help", "toolbar.verify", "toolbar.verify.help", "toolbar.inspector", "toolbar.inspector.help", "sheet.close", "mode.loading", "menu.reader",
        ]
        for key in keys {
            #expect(ReaderText.string(key) != key, "\(key)")
        }
        #expect(ReaderText.string("toolbar.verify") == "Verify…")
    }
}

@Suite("Reader window: route problems")
@MainActor
struct ReaderRouteProblemTests {
    @Test func routeErrorsReadAsSentences() {
        #expect(ReaderRouteError.message(for: ReaderRouteError.unknownRepository("nope")) == "Plumb doesn't know a repository called \u{201C}nope\u{201D}. It may have been removed.")
        #expect(ReaderRouteError.message(for: ReaderRouteError.unknownRepository(nil)) == "Plumb can't find the repository this document belongs to. It may have been removed.")
        #expect(ReaderRouteError.message(for: ReaderRouteError.noDocument) == "This link doesn't point to a document.")
    }

    @Test func serviceErrorsShowPlumbsSentenceNeverTheRawMessage() {
        let error = PlumbClientError.rpc(RPCError(code: -32000, message: "document not found"))
        let text = ReaderRouteError.message(for: error)
        #expect(!text.contains("document not found"))
        #expect(!text.lowercased().contains("plumbd"))
    }

    @Test func otherErrorsGetAGenericLineNotTheirDescription() {
        struct Odd: Error {}
        let text = ReaderRouteError.message(for: Odd())
        #expect(text == "Plumb can't open this document right now. Check that Plumb is running, then try again.")
        #expect(!text.contains("Odd"))
    }
}

@MainActor
private final class RecordingHaptic: HapticPerforming {
    private(set) var count = 0
    func alignment() {
        count += 1
    }
}

/// Document > Verify... never does nothing (fp-25c, A14), and the seal reacts to a confirmed Verify (A15).
@Suite("Reader window: verify")
@MainActor
struct ReaderWindowTests {
    private let haptic = RecordingHaptic()

    private func model() -> ReaderWindowModel {
        let app = ReaderAppModel(arguments: ["Plumb"], managesConnection: false)
        return ReaderWindowModel(route: DocumentRoute(docUID: "d_1"), app: app, openWindow: { _ in }, haptic: haptic)
    }

    @Test func verifyBeforeADocumentIsOpenOpensASheetThatSaysWhy() {
        let window = model()
        #expect(window.commandState.canVerify == false)
        window.showVerify()
        guard case let .cannotVerify(blocker)? = window.sheet else {
            Issue.record("expected the cannot-verify sheet, got \(String(describing: window.sheet))")
            return
        }
        #expect(blocker == .notWatched)
        #expect(blocker.message.hasPrefix("Plumb can only verify documents inside a repository it watches"))
    }

    @Test func verifyThroughTheMenuCommandOpensTheSameSheet() {
        let window = model()
        ReaderCommands.perform("document.verify", in: window)
        #expect(window.sheet != nil)
    }

    @Test func everyReasonHasAPlainSentenceWithANextStep() {
        for blocker in [VerifyBlocker.notWatched, .stillReading, .pastVersion, .deleted, .tooLarge, .emptyFile, .problem] {
            #expect(blocker.message != "verify.blocked.\(blocker.rawValue)", "\(blocker)")
            #expect(blocker.message.hasSuffix("."), "\(blocker)")
        }
        #expect(ReaderText.string("verify.blocked.title") != "verify.blocked.title")
    }

    @Test func returnInTheVerifySheetSealsTheWindow() {
        // Return is the sheet's default action: it confirms, and the sheet reports `.confirmed` to the window.
        let window = model()
        window.sheet = .verify
        window.verifyClosed(.confirmed)
        #expect(window.sheet == nil)
        #expect(window.sealCount == 1)
        #expect(haptic.count == 1)
    }
}

@Suite("Reader window: the seal")
@MainActor
struct ReaderVerifyClosedTests {
    private func model(_ haptic: RecordingHaptic) -> ReaderWindowModel {
        let app = ReaderAppModel(arguments: ["Plumb"], managesConnection: false)
        return ReaderWindowModel(route: DocumentRoute(docUID: "d_1"), app: app, openWindow: { _ in }, haptic: haptic)
    }

    @Test func aConfirmedVerifyClosesTheSheetSealsAndTaps() {
        let haptic = RecordingHaptic()
        let model = model(haptic)
        model.sheet = .verify
        model.verifyClosed(.confirmed)
        #expect(model.sheet == nil)
        #expect(model.sealCount == 1)
        #expect(haptic.count == 1)
    }

    @Test func aCancelledVerifyClosesTheSheetQuietly() {
        let haptic = RecordingHaptic()
        let model = model(haptic)
        model.sheet = .verify
        model.verifyClosed(.cancelled)
        #expect(model.sheet == nil)
        #expect(model.sealCount == 0)
        #expect(haptic.count == 0)
    }
}

@Suite("Reader window: finding evidence")
@MainActor
struct ReaderFindingEvidenceTests {
    private func model() -> ReaderWindowModel {
        let app = ReaderAppModel(arguments: ["Plumb"], managesConnection: false)
        return ReaderWindowModel(route: DocumentRoute(docUID: "d_1"), app: app, openWindow: { _ in })
    }

    private func row(line: Int64?, chips: [EvidenceRef] = []) -> FindingRow {
        FindingRow(
            findingID: "f_7", ruleID: "integrity.broken_link", ruleVersion: 1, category: .integrity, severity: .high, state: .suspected,
            basis: .observed, title: "t", line: line, strongestEvidence: EvidenceLine(basis: .observed, text: "e", evidence: chips),
            detectedAt: Date(timeIntervalSince1970: 0), evidenceChanged: false
        )
    }

    @Test func theFindingsTabOpensAFindingOnItsLine() {
        let window = model()
        window.openFinding(row(line: 12))
        #expect(window.requestedEvidence == EvidenceTarget(findingID: "f_7", lineStart: 12))
    }

    @Test func aFindingWithoutALineMarksNothing() {
        let window = model()
        window.openFinding(row(line: nil))
        #expect(window.requestedEvidence == nil)
    }

    @Test func theChangedNoteShowsOnlyWhenTheTextChanged() {
        let window = model()
        #expect(window.evidenceNotice == nil)
    }
}

@Suite("Reader window: history and tabs")
@MainActor
struct ReaderHistoryTests {
    private final class Opened {
        var windows: [DocumentRoute] = []
        var tabs: [DocumentRoute] = []
    }

    private func model(_ opened: Opened = Opened(), docUID: String = "d_1") -> ReaderWindowModel {
        let app = ReaderAppModel(arguments: ["Plumb"], managesConnection: false)
        return ReaderWindowModel(
            route: DocumentRoute(docUID: docUID), app: app, openWindow: { opened.windows.append($0) }, openTab: { route, _ in opened.tabs.append(route) }
        )
    }

    @Test func followingALinkInTheSameTabPushesAStepAndBackReturns() {
        let window = model()
        #expect(!window.canGoBack && !window.canGoForward)
        window.navigate(to: DocumentRoute(docUID: "d_2"))
        window.navigate(to: DocumentRoute(docUID: "d_3"))
        #expect(window.route.docUID == "d_3" && window.canGoBack)
        window.goBack()
        #expect(window.route.docUID == "d_2" && window.canGoForward)
        window.goBack()
        #expect(window.route.docUID == "d_1" && !window.canGoBack)
        window.goForward()
        #expect(window.route.docUID == "d_2")
        window.navigate(to: DocumentRoute(docUID: "d_9"))
        #expect(!window.canGoForward, "a new step clears what was ahead")
        #expect(window.sceneRoute.docUID == "d_1", "the scene's identity does not move")
    }

    @Test func theCommandTargetFollowsTheWindowsHistory() {
        let window = model()
        let target = ReaderWindowCommandTarget(model: window)
        #expect(!target.canGoBack && !target.canGoForward)
        window.navigate(to: DocumentRoute(docUID: "d_2"))
        #expect(target.canGoBack)
        target.goBack()
        #expect(window.route.docUID == "d_1" && target.canGoForward)
        target.goForward()
        #expect(window.route.docUID == "d_2" && !target.canGoForward)
    }

    @Test func eachTabHasItsOwnHistory() {
        let first = model(docUID: "d_1")
        let second = model(docUID: "d_5")
        first.navigate(to: DocumentRoute(docUID: "d_2"))
        #expect(first.canGoBack && !second.canGoBack)
        #expect(second.route.docUID == "d_5")
    }

    @Test func theOpenLinksInChoiceDecidesWhereARouteOpens() {
        let opened = Opened()
        let window = model(opened)
        let route = DocumentRoute(docUID: "d_2")
        window.open(route, as: .newTab)
        window.open(route, as: .newWindow)
        #expect(opened.tabs == [route] && opened.windows == [route])
        #expect(!window.canGoBack, "neither touches this window's history")
        window.open(route, as: .sameTab)
        #expect(window.route == route && window.canGoBack)
    }
}
