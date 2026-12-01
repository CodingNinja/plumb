import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The file page's model (b2-43): the documents that name a file, the system it sits in, the findings about it and its code.
@Suite("File page model", .serialized)
struct FilePageModelTests {
    typealias F = PageFixtures

    @MainActor
    private func loaded(_ repo: String, path: String = "src/trim/Trim.swift", _ configure: (PageTestBackend) -> Void = { _ in })
        async throws -> (FilePageModel, PageTestBackend)
    {
        let backend = PageTestBackend {
            Self.script($0)
            configure($0)
        }
        let model = FilePageModel(scope: F.scope(repo), path: path, backend: backend)
        model.start()
        #expect(await eventually { model.phase != .loading && (model.phase != .loaded || model.code != .loading) })
        return (model, backend)
    }

    private static func script(_ backend: PageTestBackend) {
        backend.files = { _ in
            F.page("src/trim/Trim.swift", language: "swift", [
                F.mention("docs/old.md", kind: .mention, sentence: "Trim.swift clamps at 10 Hz."),
                F.mention("docs/design.md", sentence: "See Trim.swift."),
                F.mention("decisions/0007.md"),
                F.mention("docs/unlisted.md"),
            ])
        }
        backend.documents = { _ in
            F.documents([
                F.document("docs/old.md", title: "Old notes", daysAgo: 20),
                F.document("docs/design.md", title: "Design", daysAgo: 2),
                F.document("decisions/0007.md", title: "Trim at 10 Hz", kind: "decision", daysAgo: 5),
            ])
        }
        backend.systems = { _ in
            F.systems([
                F.system("trim", title: "Trim", roots: ["src/trim"]),
                F.system("src", title: "Everything", roots: ["src"]),
                F.system("sub", title: "Trim sub", roots: ["src/trim/sub"], parent: "trim"),
            ])
        }
        backend.findings = { _ in F.findings([]) }
        backend.code = { params in F.peek(params.path ?? "", ["import Foundation", "struct Trim {}"]) }
    }

    @MainActor @Test("the page names the file and its folder, and lists the documents that name it newest first")
    func documentsThatNameTheFile() async throws {
        let (model, _) = try await loaded("r_file_main")
        defer { model.stop() }
        #expect(model.name == "Trim.swift")
        #expect(model.folder == "src/trim")
        #expect(model.language == "swift")
        #expect(model.documentsAbout.map(\.title) == ["Design", "Old notes", "unlisted.md"])
    }

    @MainActor @Test("a decision or an idea that names the file is listed apart from ordinary documents")
    func decisionsAndIdeasApart() async throws {
        let (model, _) = try await loaded("r_file_decisions") {
            $0.documents = { _ in
                F.documents([
                    F.document("docs/design.md", title: "Design"),
                    F.document("decisions/0007.md", title: "Trim at 10 Hz", kind: "decision"),
                    F.document("ideas/faster.md", title: "Faster trim", kind: "idea.proposal"),
                ])
            }
            $0.files = { _ in F.page("src/trim/Trim.swift", [F.mention("docs/design.md"), F.mention("decisions/0007.md"), F.mention("ideas/faster.md")]) }
        }
        defer { model.stop() }
        #expect(model.decisionsAndIdeas.map(\.title).sorted() == ["Faster trim", "Trim at 10 Hz"])
        #expect(model.documentsAbout.map(\.title) == ["Design"])
    }

    @MainActor @Test("the innermost system that holds the file is its system, and every containing system is listed")
    func theFilesSystem() async throws {
        let (model, _) = try await loaded("r_file_system")
        defer { model.stop() }
        #expect(model.system?.key == "trim")
        #expect(model.containingSystems.map(\.key) == ["trim", "src"])
        let (nested, _) = try await loaded("r_file_system2", path: "src/trim/sub/Deep.swift")
        defer { nested.stop() }
        #expect(nested.system?.key == "sub")
        #expect(nested.containingSystems.map(\.key) == ["sub", "trim", "src"])
        let (outside, _) = try await loaded("r_file_system3", path: "tools/run.sh")
        defer { outside.stop() }
        #expect(outside.system == nil)
    }

    @MainActor @Test("the code is read from the first line, up to the most lines the daemon allows")
    func theCode() async throws {
        let seen = Seen<LineRange?>()
        let (model, _) = try await loaded("r_file_code") {
            $0.code = { params in
                seen.add(params.lineRange)
                return F.peek(params.path ?? "", ["a", "b", "c"], language: "swift")
            }
        }
        defer { model.stop() }
        #expect(model.code == .lines(start: 1, ["a", "b", "c"], language: "swift"))
        #expect(seen.all == [LineRange(start: 1, end: Int64(FilePage.maxLines))])
        #expect(FilePage.previewLines < FilePage.maxLines)
    }

    @MainActor @Test("a file the index does not know yet says so and never asks for its code")
    func notIndexed() async throws {
        let (model, backend) = try await loaded("r_file_unknown") {
            $0.files = { _ in F.page("src/trim/Trim.swift", known: false) }
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(model.code == .notIndexed)
        #expect(!backend.calls.contains { $0.hasPrefix("code.peek") })
    }

    @MainActor @Test("code that cannot be shown says why in words and the rest of the page still loads")
    func codeUnavailable() async throws {
        let (model, _) = try await loaded("r_file_nocode") { $0.code = nil }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        guard case .unavailable = model.code else { Issue.record("expected unavailable, got \(model.code)"); return }
        #expect(model.documentsAbout.count == 3)
    }

    @MainActor @Test("systems, findings and the document list are extras: each failing leaves a section empty, not the page")
    func extrasCanFail() async throws {
        let (model, _) = try await loaded("r_file_extras") {
            $0.systems = nil
            $0.findings = nil
            $0.documents = nil
        }
        defer { model.stop() }
        #expect(model.phase == .loaded)
        #expect(model.system == nil)
        #expect(model.findings.isEmpty)
        // Without the document list the page still names the documents, by the title the wire gave or the file name.
        #expect(model.mentions.count == 4)
        #expect(model.mentions.allSatisfy { $0.document == nil })
        #expect(model.ownDocument == nil)
    }

    @MainActor @Test("a failed file read fails the page; reading it again loads it")
    func failureAndRetry() async throws {
        let failing = Switch(true)
        let (model, _) = try await loaded("r_file_fail") {
            $0.files = { _ in
                if failing.value { throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
                return F.page("src/trim/Trim.swift", [])
            }
        }
        defer { model.stop() }
        guard case .failed = model.phase else { Issue.record("expected a failed phase, got \(model.phase)"); return }
        failing.value = false
        model.reload()
        #expect(model.phase == .loading)
        #expect(await eventually { model.phase == .loaded })
    }

    @MainActor @Test("more documents than one page: the page says there are more")
    func moreMentions() async throws {
        let (model, _) = try await loaded("r_file_more") {
            $0.files = { _ in F.page("src/trim/Trim.swift", [F.mention("docs/design.md")], next: "c2") }
        }
        defer { model.stop() }
        #expect(model.hasMoreMentions)
    }

    @MainActor @Test("a stale or still-indexing answer says the page may fill in")
    func stillReading() async throws {
        let (model, _) = try await loaded("r_file_stale") {
            $0.files = { _ in
                FilesPageResult(
                    path: "src/trim/Trim.swift", known: true, isDocument: false, documents: [],
                    meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: F.day, stale: true)
                )
            }
        }
        defer { model.stop() }
        #expect(model.stillReading)
    }

    @MainActor @Test("a document opened as a file knows its own row, so it can open in the reader")
    func ownDocument() async throws {
        let (model, _) = try await loaded("r_file_doc", path: "docs/design.md") {
            $0.files = { _ in F.page("docs/design.md", []) }
        }
        defer { model.stop() }
        #expect(model.ownDocument?.title == "Design")
    }

    @Test("the profile decides how much code opens: a developer sees the whole file, anyone else a short preview")
    func codeSettingDefaults() {
        #expect(FilePage.codeSetting.defaultValue(for: .developer) == .expanded)
        #expect(FilePage.codeSetting.defaultValue(for: .reader) == .preview)
    }
}

/// Collects values a `@Sendable` handler saw.
final class Seen<Value: Sendable>: @unchecked Sendable {
    private let lock = NSLock()
    private var values: [Value] = []
    func add(_ value: Value) { lock.lock(); values.append(value); lock.unlock() }
    var all: [Value] { lock.lock(); defer { lock.unlock() }; return values }
}
