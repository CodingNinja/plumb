import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import Testing

@MainActor
@Suite("Document cards and list model")
struct DocumentCardTests {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)
    private var presenter: DocumentCardPresenter { DocumentCardPresenter(now: now, locale: Locale(identifier: "en_US")) }

    private func row(_ path: String = "docs/a.md") -> WireDocumentRow {
        DocumentRow(docUID: "d1", path: path, title: "Engine control", kind: "markdown", sizeBytes: 10)
    }

    @Test("a card shows only what the row carries; no summary falls back to the path")
    func bare() {
        let model = presenter.model(for: row())
        #expect(model.title == "Engine control")
        #expect(model.summary == "docs/a.md")
        #expect(model.freshness == .unknown && model.validity == .unknown && model.authority == .current)
        #expect(!ShellText.isCompiled(table: ShellText.libraryTable) || model.meta.contains("Not committed yet"))
        #expect(model.summarySource == nil, "extracted text is never labelled as AI")
    }

    @Test("engine values, words, author and age make the card")
    func full() {
        var r = row()
        r.summary = "How trim reaches the bus."
        r.words = 1240
        r.intent = .architecture
        r.authority = AuthorityLabel(rawValue: "source_of_truth")
        r.freshness = FreshnessBand(rawValue: "stale")
        r.validity = ValidityState(rawValue: "verified_current")
        r.lastChangedAt = now.addingTimeInterval(-3 * 86400)
        r.lastAuthor = ActorInfo(kind: .agent, name: "Claude Code")
        let model = presenter.model(for: r)
        #expect(model.summary == "How trim reaches the bus.")
        #expect(model.authority == .sourceOfTruth && model.freshness == .stale && model.validity == .verifiedCurrent)
        #expect(model.family == .reference)
        #expect(model.meta.contains("Claude Code"))
        if ShellText.isCompiled(table: ShellText.libraryTable) {
            #expect(model.meta.contains("1,240 words"))
        }
        #expect(model.spokenLabel.contains("Engine control"))
    }

    @Test("the model arranges rows for the options off the main thread and follows changes")
    func arranging() async {
        let model = DocumentsModel(scope: Scope(repoID: "r", kind: .default), backend: LibraryTestBackend())
        var a = row("a.md"); a.docUID = "a"; a.title = "Alpha"; a.intent = .plan
        var b = row("b.md"); b.docUID = "b"; b.title = "Beta"; b.intent = .plan
        model.rows = [a, b]
        await model.settled()
        #expect(model.layout.groups.map(\.id) == ["plan"])
        var options = DocumentsViewOptions()
        options.groupBy = .none
        options.ascending = false
        model.setOptions(options)
        await model.settled()
        #expect(model.layout.groups.first?.rows.map(\.docUID) == ["b", "a"])
        model.apply(.documentRemovedV1(DocumentDeleted(docUID: "a", commit: "c1")))
        await model.settled()
        #expect(model.layout.documentCount == 1)
    }
}

@MainActor
@Suite("One document card (pp-08)")
struct OneDocumentCardTests {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)
    private var presenter: DocumentCardPresenter { DocumentCardPresenter(now: now, locale: Locale(identifier: "en_US")) }

    private func row(_ uid: String = "d1", words: Int64? = 1240) -> WireDocumentRow {
        var row = DocumentRow(docUID: uid, path: "docs/\(uid).md", title: "Doc \(uid)", kind: "markdown", sizeBytes: 10)
        row.words = words
        row.summary = "First paragraph."
        row.lastChangedAt = now.addingTimeInterval(-86400)
        row.lastAuthor = ActorInfo(kind: .human, name: "Sam", isYou: false)
        return row
    }

    @Test("the card carries the summary lines setting, kept between 0 and 3")
    func summaryLines() {
        #expect(presenter.model(for: row(), summaryLines: 1).summaryLines == 1)
        #expect(presenter.model(for: row(), summaryLines: 0).summaryLines == 0)
        #expect(presenter.model(for: row(), summaryLines: 9).summaryLines == 3)
        #expect(presenter.model(for: row(), summaryLines: -2).summaryLines == 0)
    }

    @Test("a narrow card drops the length from its meta line but keeps age and who")
    func compactMeta() {
        let wide = presenter.model(for: row())
        #expect(wide.meta.contains("Sam"))
        #expect(wide.compactMeta?.contains("Sam") == true)
        #expect(wide.compactMeta?.contains("words") != true)
        #expect(presenter.meta(of: row(words: 0)).contains("words") == false, "zero words says nothing about length")
        #expect(presenter.meta(of: row(words: nil)).contains("words") == false)
    }

    @Test("you is said as 'you', and an uncommitted document says so instead of showing an age")
    func authorAndAge() {
        var mine = row()
        mine.lastAuthor = ActorInfo(kind: .human, name: "Sam", isYou: true)
        #expect(!presenter.meta(of: mine).contains("Sam"))
        var fresh = row()
        fresh.lastChangedAt = nil
        #expect(presenter.meta(of: fresh) != presenter.meta(of: row()))
    }

    @Test("a card says one health phrase, in the shared words, and reads the same words out")
    func oneHealthPhrase() {
        var r = row()
        r.freshness = FreshnessBand(rawValue: "stale")
        let card = presenter.model(for: r)
        #expect(card.healthTitle == card.healthPhrase.title)
        #expect(card.spokenLabel.lowercased().contains(card.healthTitle.lowercased()))
        #expect(card.spokenLabel.contains("Doc d1"))
        #expect(presenter.model(for: row()).healthPhrase != card.healthPhrase)
    }

    @Test("the card model is reused until the row or the lines setting changes")
    func cache() {
        let models = DocumentCardModels()
        let presenter = presenter
        let a = models.model(for: row("a"), summaryLines: 2, presenter: presenter)
        #expect(models.model(for: row("a"), summaryLines: 2, presenter: presenter) == a)
        #expect(models.model(for: row("a"), summaryLines: 1, presenter: presenter).summaryLines == 1, "a new setting rebuilds")
        var changed = row("a")
        changed.summary = "A different paragraph."
        #expect(models.model(for: changed, summaryLines: 1, presenter: presenter).summary == "A different paragraph.", "a changed row rebuilds")
    }
}
