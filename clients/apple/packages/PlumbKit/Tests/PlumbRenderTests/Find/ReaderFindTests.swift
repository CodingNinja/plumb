import AppKit
import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// b2-34: the reader's find bar searches the whole document, tables included.
@Suite("Reader find")
@MainActor
struct ReaderFindTests {
    // MARK: The searched text (pure)

    @Test func aTableReadsAsItsCellsInPlaceOfItsAttachment() {
        let find = ReaderFindText(text: "Intro\n\u{FFFC}\nOutro\n", tables: [(6, ReaderFindText.tableText(header: ["Task", "Owner"], rows: [["Tables", "Mira"]]))])
        #expect(find.string == "Intro\nTask\tOwner\nTables\tMira\nOutro\n")
        #expect(find.matches(of: "mira").count == 1)
        #expect(find.matches(of: "tables") == [NSRange(location: 17, length: 6)])
        #expect(find.matches(of: "o").count == 4)
    }

    @Test func aMatchInATableMapsToItsAttachmentAndBack() {
        let find = ReaderFindText(text: "Intro\n\u{FFFC}\nOutro\n", tables: [(6, "A\tB")])
        let match = NSRange(location: 6, length: 1)
        #expect(find.real(forVirtual: match) == NSRange(location: 6, length: 1))
        // Text after the table is shifted by the difference in length.
        let outro = (find.string as NSString).range(of: "Outro")
        #expect(find.real(forVirtual: outro) == NSRange(location: 8, length: 5))
        #expect(find.virtual(forReal: NSRange(location: 8, length: 5)) == outro)
        // The attachment character stands for the whole table.
        #expect(find.virtual(forReal: NSRange(location: 6, length: 1)) == NSRange(location: 6, length: 3))
        // A match that runs from text into the table covers both in the installed text.
        #expect(find.real(forVirtual: NSRange(location: 3, length: 5)) == NSRange(location: 3, length: 4))
    }

    @Test func aDocumentWithoutTablesMapsOneToOne() {
        let find = ReaderFindText(text: "Plain text, no tables.", tables: [])
        #expect(find.string == "Plain text, no tables.")
        #expect(find.real(forVirtual: NSRange(location: 6, length: 4)) == NSRange(location: 6, length: 4))
        #expect(find.virtual(forReal: NSRange(location: 6, length: 4)) == NSRange(location: 6, length: 4))
        #expect(find.matches(of: "").isEmpty)
    }

    @Test func anEmptyTableStillHasAPlace() {
        let find = ReaderFindText(text: "a\u{FFFC}b", tables: [(1, "")])
        #expect(find.length == 3)
        #expect(find.real(forVirtual: NSRange(location: 2, length: 1)) == NSRange(location: 2, length: 1))
    }

    @Test func matchesIgnoreCaseAndAccents() {
        let find = ReaderFindText(text: "Café CAFE cafe", tables: [])
        #expect(find.matches(of: "cafe").count == 3)
    }

    @Test func announcementsArePlural() {
        #expect(!ReaderFindText.announcement(count: 0).isEmpty)
        #expect(ReaderFindText.announcement(count: 1) != ReaderFindText.announcement(count: 2))
    }

    // MARK: The reader

    private func readerWithTable() async throws -> TextKitHarness {
        var tree = SyntheticTree()
        let before = tree.quoteParagraph("Before the table, owner mentioned here.")
        let table = tree.table(header: TableFixtures.simple.header, rows: TableFixtures.simple.rows)
        let code = tree.code(language: "go", "func owner() {}\n")
        let extensions = RenderExtensions(builders: [TableExtension(), CodeBlockExtension(catalog: CodeBlockCatalog())], attachmentProviders: [TableAttachmentProvider(copy: { _, _ in })])
        let document = try await RenderService().build(firstPage: tree.page([before, table, code]), context: .standard, extensions: extensions)
        let harness = TextKitHarness(size: CGSize(width: 900, height: 700), extensions: extensions)
        try harness.install(document)
        return harness
    }

    @Test func theReaderSearchesTableCellsCodeAndText() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let reader = harness.reader
        #expect(reader.canFind)
        // "Owner": the paragraph, the table header, the code line.
        #expect(reader.findMatchCount(for: "owner") == 3)
        // "Mira" is only in the table (twice).
        #expect(reader.findMatchCount(for: "mira") == 2)
        #expect(reader.findClient.stringLength() == reader.findClient.text.length)
    }

    @Test func matchesHaveRectanglesToHighlightAndScrollTo() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let client = harness.reader.findClient
        let owner = try #require(client.text.matches(of: "owner").first)
        let rects = try #require(client.rects(forCharacterRange: owner))
        #expect(!rects.isEmpty)
        let inTable = try #require(client.text.matches(of: "mira").first)
        #expect(client.text.touchesTable(inTable))
        #expect(!(client.rects(forCharacterRange: inTable) ?? []).isEmpty)
    }

    @Test func selectingAMatchSelectsItsInstalledRange() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let client = harness.reader.findClient
        let match = try #require(client.text.matches(of: "before").first)
        client.selectedRanges = [NSValue(range: match)]
        #expect(harness.reader.nsTextView.selectedRange() == client.text.real(forVirtual: match))
        #expect(client.firstSelectedRange == match)
        #expect(harness.reader.canUseSelectionForFind)
    }

    @Test func theFindBarOpensClosesAndNeverReplaces() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let reader = harness.reader
        #expect(!reader.isFindBarVisible)
        reader.showFindBar()
        #expect(reader.isFindBarVisible)
        #expect(!reader.client(allowsReplace: ()))
        reader.hideFindBar()
        #expect(!reader.isFindBarVisible)
        #expect(!reader.validateFindAction(.replaceAll))
    }

    @Test func aNewInstallSearchesTheNewText() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        #expect(harness.reader.findMatchCount(for: "mira") == 2)
        let document = try await ReaderTypographyTests.coreDocument()
        try harness.install(document)
        #expect(harness.reader.findMatchCount(for: "mira") == 0)
    }

    /// NSTextFinder's incremental search reads the string on a background queue: that read must not trap (it crashed
    /// the app on the first keystroke) and must see the current text, including after a new install with the bar open.
    @Test func theFinderReadsTheTextOffTheMainThread() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let reader = harness.reader
        reader.showFindBar()
        let client = reader.findClient
        let read: @Sendable () async -> (String, Int, Int) = {
            await Task.detached {
                var range = NSRange()
                var boundary = ObjCBool(false)
                let piece = client.string(at: 0, effectiveRange: &range, endsWithSearchBoundary: &boundary)
                return (piece, client.stringLength(), range.length)
            }.value
        }
        let (first, length, range) = await read()
        #expect(first == client.text.string)
        #expect(length == client.text.length)
        #expect(range == length)
        try harness.install(try await ReaderTypographyTests.coreDocument())
        let (second, _, _) = await read()
        #expect(second == client.text.string)
        #expect(!second.contains("Mira"))
    }
}

private extension ReaderTextView {
    /// The finder client never offers Replace.
    func client(allowsReplace _: Void) -> Bool {
        findClient.isEditable || findClient.shouldReplaceCharacters(inRanges: [], with: [])
    }
}
