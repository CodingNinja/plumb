import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The folder page's model (b2-40, b2-48, pp-13): what a person sees when they open a folder, answered from the reads the
/// daemon already has. Each test uses its own repository id, because the documents tree is cached per scope.
@Suite("Folder page model", .serialized)
struct FolderPageModelTests {
    typealias F = PageFixtures

    @MainActor private func loaded(
        _ repo: String, path: String, _ configure: (PageTestBackend) -> Void
    ) async throws -> (FolderPageModel, PageTestBackend) {
        let backend = PageTestBackend(configure)
        let model = FolderPageModel(scope: F.scope(repo), path: path, backend: backend)
        model.start()
        #expect(await eventually { model.phase != .loading && (model.phase != .loaded || model.mentionsState != .loading) })
        return (model, backend)
    }

    private static let documents: DocumentsListResult = F.documents([
        F.document("README.md", title: "The project"),
        F.document("src/trim/README.md", title: "Trim"),
        F.document("src/trim/design.md", title: "Trim design", daysAgo: 3),
        F.document("src/trim/sub/notes.md", title: "Sub notes"),
        F.document("src/other/readme.md", title: "Other"),
    ])

    private static func configure(_ backend: PageTestBackend) {
        backend.documents = { _ in documents }
        backend.folders = { params in
            switch params.path {
            case "src/trim":
                F.listing("src/trim", [
                    F.entry("src/trim/sub", folder: true), F.entry("src/trim/assets", folder: true),
                    F.entry("src/trim/Trim.swift", language: "swift"), F.entry("src/trim/README.md", document: true),
                    F.entry("src/trim/design.md", document: true),
                ])
            default:
                F.listing(params.path, [F.entry("src", folder: true), F.entry("README.md", document: true)])
            }
        }
        backend.systems = { _ in
            F.systems([
                F.system("trim", title: "Trim", roots: ["src/trim"], files: 40, openFindings: 2),
                F.system("sub", title: "Trim sub", roots: ["src/trim/sub"], files: 8, parent: "trim", openFindings: 1),
                F.system("other", title: "Other", roots: ["src/other"], files: 12),
            ])
        }
        backend.source = { params in
            SourcePage(
                docUID: params.docUID, contentOid: "oid", lines: [SourceLine(number: 1, startOffset: 0, text: "# Trim"), SourceLine(number: 2, startOffset: 7, text: "Trims clips.")],
                totalLines: 2, sizeBytes: 20, meta: F.meta
            )
        }
        backend.files = { _ in F.page("src/trim", [F.mention("docs/old.md", sentence: "See src/trim."), F.mention("docs/new.md", kind: .mention)]) }
        backend.decisions = { _ in
            DecisionsListResult(decisions: [
                F.decision("D-1", title: "Trim at 10 Hz", source: "src/trim/design.md"),
                F.decision("D-2", title: "Elsewhere", source: "src/other/readme.md"),
            ], meta: F.meta)
        }
        backend.ideas = { _ in IdeasListResult(ideas: [F.idea("I-1", title: "Faster trim", source: "src/trim/sub/notes.md")], meta: F.meta) }
        backend.findings = { _ in F.findings([], confirmed: 2, suspected: 1) }
    }

    @MainActor @Test("a folder lists its subfolders in Finder's order, counts its files and shows its README")
    func theFolderAsAPersonSeesIt() async throws {
        let (model, _) = try await loaded("r_fp_main", path: "src/trim") { Self.configure($0) }
        defer { model.stop() }
        #expect(model.subfolders == ["src/trim/assets", "src/trim/sub"])
        #expect(model.folderCount == 2)
        #expect(model.fileCount == 3)
        #expect(model.documentsHere.map(\.title) == ["Trim design", "Trim"])
        #expect(model.readmeDocument?.path == "src/trim/README.md")
        #expect(await eventually { model.readme == .lines(["# Trim", "Trims clips."]) })
    }

    @MainActor @Test("the areas are the systems inside the folder, biggest first; the folder's own system is named apart")
    func areasAndOwnSystem() async throws {
        let (model, _) = try await loaded("r_fp_areas", path: "src/trim") { Self.configure($0) }
        defer { model.stop() }
        #expect(model.areas.map(\.key) == ["sub"])
        #expect(model.ownSystem?.key == "trim")
        #expect(model.enclosingSystem == nil)
        // What may be out of date counts the areas and the folder's own system together.
        #expect(model.openFindings == 3)
        #expect(model.systemCards.keys.sorted() == ["other", "sub", "trim"])
    }

    @MainActor @Test("a folder inside a system says which system it is part of")
    func enclosingSystem() async throws {
        let (model, _) = try await loaded("r_fp_enclosing", path: "src/trim/sub") { Self.configure($0) }
        defer { model.stop() }
        #expect(model.ownSystem?.key == "sub")
        #expect(model.enclosingSystem?.key == "trim")
        let (assets, _) = try await loaded("r_fp_enclosing2", path: "src/trim/assets") { Self.configure($0) }
        defer { assets.stop() }
        #expect(assets.ownSystem == nil)
        #expect(assets.enclosingSystem?.key == "trim")
    }

    @MainActor @Test("the repository root shows only top-level areas, asks for no mentions and records no decisions as 'about' it")
    func theRoot() async throws {
        let (model, backend) = try await loaded("r_fp_root", path: "") { Self.configure($0) }
        defer { model.stop() }
        #expect(model.areas.map(\.key) == ["trim", "other"])
        #expect(model.ownSystem == nil)
        try await Task.sleep(for: .milliseconds(100))
        #expect(model.concerning.isEmpty)
        #expect(model.mentionsState == .loaded)
        #expect(model.mentions.isEmpty)
        #expect(!backend.calls.contains { $0.hasPrefix("files.page") })
        #expect(!backend.calls.contains("decisions.list"))
    }

    @MainActor @Test("decisions and ideas recorded in the folder's documents are listed; those elsewhere are not")
    func decisionsAndIdeasHere() async throws {
        let (model, _) = try await loaded("r_fp_concerns", path: "src/trim") { Self.configure($0) }
        defer { model.stop() }
        #expect(await eventually { model.concerning.count == 2 })
        #expect(model.concerning.map(\.id) == ["decision-D-1", "idea-I-1"])
        #expect(model.concerning.first?.title == "Trim at 10 Hz")
    }

    @MainActor @Test("documents that name the folder come newest first; a document that is not in the list goes last")
    func mentionsAreOrdered() async throws {
        let (model, _) = try await loaded("r_fp_mentions", path: "src/trim") {
            Self.configure($0)
            $0.documents = { _ in F.documents([F.document("src/trim/README.md"), F.document("docs/old.md", title: "Old notes", daysAgo: 30), F.document("docs/new.md", title: "New notes", daysAgo: 1)]) }
            $0.files = { _ in F.page("src/trim", [F.mention("docs/ghost.md"), F.mention("docs/old.md"), F.mention("docs/new.md")], next: "more") }
        }
        defer { model.stop() }
        #expect(model.mentions.map(\.title) == ["New notes", "Old notes", "ghost.md"])
        #expect(model.mentionsMore)
        #expect(model.mentionsState == .loaded)
    }

    @MainActor @Test("when the mention check fails the page still loads and says it could not check")
    func mentionsCanBeUnavailable() async throws {
        let (model, _) = try await loaded("r_fp_nomentions", path: "src/trim") {
            Self.configure($0)
            $0.files = nil
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(model.mentionsState == .unavailable)
    }

    @MainActor @Test("what may need a look counts confirmed and suspected findings; a stale index says it is still reading")
    func attention() async throws {
        let (model, _) = try await loaded("r_fp_attention", path: "src/trim") {
            Self.configure($0)
            $0.findings = { params in
                #expect(params.path == "src/trim/")
                return F.findings([], confirmed: 4, suspected: 3, stale: true)
            }
        }
        defer { model.stop() }
        #expect(await eventually { model.attentionLoaded })
        #expect(model.attentionTotal == 7)
        #expect(model.stillReading)
    }

    @MainActor @Test("a daemon with no findings read leaves the section unanswered, not 'nothing needs a look'")
    func attentionUnknown() async throws {
        let (model, backend) = try await loaded("r_fp_noattention", path: "src/trim") {
            Self.configure($0)
            $0.findings = nil
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(await eventually { backend.calls.contains("findings.page:src/trim/") })
        try await Task.sleep(for: .milliseconds(100))
        #expect(!model.attentionLoaded)
    }

    @MainActor @Test("a daemon without the folder listing keeps the page, with the folders the documents tree knows")
    func fallsBackToTheDocumentsTree() async throws {
        let (model, _) = try await loaded("r_fp_fallback", path: "src/trim") {
            Self.configure($0)
            $0.folders = nil
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(model.entries == nil)
        #expect(model.fileCount == nil)
        #expect(model.subfolders == ["src/trim/sub"])
    }

    @MainActor @Test("a failed documents read fails the page with the error; Try Again loads it")
    func failureAndRetry() async throws {
        let failing = Switch(true)
        let (model, _) = try await loaded("r_fp_fail", path: "src/trim") {
            Self.configure($0)
            let good = Self.documents
            $0.documents = { _ in
                if failing.value { throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
                return good
            }
        }
        defer { model.stop() }
        guard case .failed = model.phase else { Issue.record("expected a failed phase, got \(model.phase)"); return }
        failing.value = false
        model.reload()
        #expect(model.phase == .loading)
        #expect(await eventually { model.phase == .loaded })
    }

    @MainActor @Test("systems failing leaves the areas out but never the page")
    func systemsAreExtra() async throws {
        let (model, _) = try await loaded("r_fp_nosystems", path: "src/trim") {
            Self.configure($0)
            $0.systems = nil
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(model.areas.isEmpty)
    }

    @MainActor @Test("an opened subfolder says it is reading, then lists its children; a failure says so and retry reads again")
    func subfolderListing() async throws {
        let attempts = Switch(true)
        let (model, _) = try await loaded("r_fp_children", path: "src/trim") {
            Self.configure($0)
            $0.folders = { params in
                if params.path == "src/trim/sub" {
                    if attempts.value { throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
                    return F.listing("src/trim/sub", [F.entry("src/trim/sub/deep.swift", language: "swift")])
                }
                return F.listing(params.path, [F.entry("src/trim/sub", folder: true)])
            }
        }
        defer { model.stop() }
        #expect(model.children(of: "src/trim/sub").map(\.id) == ["s:reading:src/trim/sub"])
        model.loadChildren(of: "src/trim/sub")
        #expect(await eventually { model.listings["src/trim/sub"] == .failed })
        #expect(model.children(of: "src/trim/sub").map(\.id) == ["s:failed:src/trim/sub"])
        attempts.value = false
        model.loadChildren(of: "src/trim/sub")
        #expect(model.listings["src/trim/sub"] == .failed, "without retry the failure stays")
        model.loadChildren(of: "src/trim/sub", retry: true)
        #expect(await eventually { model.children(of: "src/trim/sub").map(\.id) == ["c:src/trim/sub/deep.swift"] })
    }

    @MainActor @Test("an empty subfolder says it is empty, and a listing cut short says so")
    func emptyAndPartialSubfolders() async throws {
        let (model, _) = try await loaded("r_fp_empty", path: "src/trim") {
            Self.configure($0)
            $0.folders = { params in
                switch params.path {
                case "src/trim/none": F.listing(params.path, [])
                case "src/trim/big": F.listing(params.path, [F.entry("src/trim/big/a.swift")], next: "c2")
                default: F.listing(params.path, [])
                }
            }
        }
        defer { model.stop() }
        model.loadChildren(of: "src/trim/none")
        #expect(await eventually { model.children(of: "src/trim/none").map(\.id) == ["s:empty:src/trim/none"] })
        // The daemon says there is more: the model follows the cursor up to its cap, so a fixture that always answers
        // "more" ends at the cap with the partial line.
        model.loadChildren(of: "src/trim/big")
        #expect(await eventually { model.children(of: "src/trim/big").last?.id == "s:partial:src/trim/big" })
    }
}

/// The profile decides how a folder opens (pp-13).
@Suite("Folder page profile setting")
struct FolderPageSettingTests {
    @Test("a developer opens on Files, anyone else on the plain Overview")
    func defaults() {
        #expect(FolderPage.viewSetting.defaultValue(for: .developer) == .files)
        #expect(FolderPage.viewSetting.defaultValue(for: .reader) == .overview)
        #expect(FolderView.allCases == [.overview, .files])
    }

    @Test("Overview and Files each have a name and a symbol a person can tell apart")
    func names() {
        #expect(String(localized: FolderView.overview.title) != String(localized: FolderView.files.title))
        #expect(!String(localized: FolderView.overview.title).contains("folder.view"), "a raw key means the string table is missing")
        #expect(FolderView.overview.symbolName != FolderView.files.symbolName)
    }
}

/// A switch a `@Sendable` handler reads while the test flips it.
final class Switch: @unchecked Sendable {
    private let lock = NSLock()
    private var stored: Bool
    init(_ value: Bool) { stored = value }
    var value: Bool {
        get { lock.lock(); defer { lock.unlock() }; return stored }
        set { lock.lock(); stored = newValue; lock.unlock() }
    }
}
