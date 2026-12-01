import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// qa-06: nothing a person reads in the reader names the daemon, a commit pointer, a lockfile or a catalog key, and
/// every kind of read problem reads as a plain sentence.
@Suite("qa-06 plain words")
@MainActor
struct Qa06PlainWordsTests {
    /// The English value of every string in the reader's catalogs (the comment is for translators, not for people).
    private func values(of table: String) throws -> [String: String] {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/PlumbRender/Resources/\(table).xcstrings")
        let root = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: url)) as? [String: Any])
        let strings = try #require(root["strings"] as? [String: Any])
        var out: [String: String] = [:]
        for (key, entry) in strings {
            let unit = ((entry as? [String: Any])?["localizations"] as? [String: Any])?["en"] as? [String: Any]
            if let value = (unit?["stringUnit"] as? [String: Any])?["value"] as? String {
                out[key] = value
            }
        }
        return out
    }

    private static let tables = [
        "ReaderSession", "ReaderScreen", "ReaderInspector", "ReaderSheets", "ReaderAccessibility", "ReaderEvidence", "ReaderLinks", "ReaderModes",
    ]

    @Test func noReaderSentenceNamesInternals() throws {
        let banned = ["plumbd", "lockfile", "(HEAD)", "sig %", "UTF-8", "Showing nothing is safer", "Update Plumb or"]
        for table in Self.tables {
            for (key, value) in try values(of: table) {
                for word in banned {
                    #expect(!value.contains(word), "\(table).\(key) says \"\(word)\": \(value)")
                }
            }
        }
    }

    @Test func noBannerOrErrorSentenceUsesAnEmDash() throws {
        for table in ["ReaderScreen", "ReaderSession", "ReaderSheets"] {
            for (key, value) in try values(of: table) {
                #expect(!value.contains("\u{2014}"), "\(table).\(key) has an em dash: \(value)")
            }
        }
    }

    @Test func theInspectorsFifthTabIsCalledVerification() {
        #expect(InspectorTab.lock.title == "Verification")
        #expect(InspectorTab.lock.help.hasPrefix("Verification:"))
        #expect(!InspectorTab.lock.help.contains("working on this document"))
    }

    @Test func everyKindOfProblemReadsAsOneSentenceWithoutTheCatalogKey() {
        for kind in ReaderError.Kind.allCases {
            let message = ReaderError(kind: kind).message
            #expect(!message.isEmpty)
            #expect(!message.hasPrefix("error."), "\(kind) shows its key: \(message)")
            #expect(!message.lowercased().contains("plumbd"), "\(kind): \(message)")
        }
    }

    @Test func aCancelledOpenIsNeverTheWordCancelled() {
        #expect(ReaderError(kind: .cancelled).message != "Cancelled.")
    }

    @Test func aReadProblemSaysWhatHappenedWithoutFileEncodingJargon() {
        var details = ["path": "x.md", "commit": "2d5dd6d"]
        let encoding = ReaderError(kind: .unreadable, messageKey: "reader.problem.encoding", details: details)
        #expect(encoding.message == "x.md isn't plain text Plumb can read. Showing the last version it saved (2d5dd6d).")
        details["commit"] = nil
        let none = ReaderError(kind: .unreadable, messageKey: "reader.problem.blob_unavailable", details: details)
        #expect(none.message == "Plumb hasn't loaded the text of x.md yet. Try again in a moment.")
    }

    @Test func theDescribesAnEarlierVersionJudgmentSaysSo() {
        #expect(ReaderFindingAction.describesPast.localizedTitle == "Describes an earlier version")
    }
}
