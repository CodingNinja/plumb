import PlumbClient
import PlumbDesign
import SwiftUI

/// Everything the header shows, derived from documents.get and the render's frontmatter. Pure and testable: the
/// header view only draws it (APP_DESIGN 4.5.9, 4.1.2).
public struct ReaderHeaderModel: Equatable, Sendable {
    public struct Lifecycle: Equatable, Sendable {
        public var value: DSLifecycle
        public var title: String
        /// Inferred rather than declared: drawn dashed (believed, not declared).
        public var isInferred: Bool
    }

    public struct Seal: Equatable, Sendable {
        public var validity: DSValidity
        /// "Verified 13 Nov · a83f21d · by you"; nil when there was no verification (the mark says "Never verified").
        public var text: String?
        public var reason: String?
    }

    public struct Authority: Equatable, Sendable {
        public var value: DSAuthority
        public var isInferred: Bool
        public var reason: String?
        public var successor: DocRef?
    }

    public struct Property: Equatable, Sendable, Identifiable {
        public var key: String
        public var value: String
        public var id: String { key }
    }

    public var title: String
    public var path: String
    public var intentFamily: DSIntentFamily
    public var intentSymbol: DS.Symbol.Intent
    public var intentTitle: String
    /// Technical: the path, the branch when known, "3,120 words" and "12 min", in this order. Plain: the folder in
    /// words ("In the “specs” folder"), "3,120 words" and "12 min"; the path and branch move to `locationHelp`.
    public var metaParts: [String]
    /// The full path and the branch, for the meta line's tooltip and VoiceOver hint (plain wording only; the technical
    /// line shows them itself).
    public var locationHelp: String?
    public var lifecycle: Lifecycle?
    public var tags: [String]
    /// The verification seal's facts. The header no longer draws a seal: the sentence carries it (pp-10), and the
    /// verification text goes into the sentence's tooltip.
    public var seal: Seal
    /// The one sentence about this page: what the person needs to know (is it still true?).
    public var sentence: ReaderSentenceModel
    public var authority: Authority?
    /// The properties the strip shows as chips (status, tags, supersedes, last_verified, created_by), in that order.
    public var properties: [Property]
    /// The number of frontmatter keys (documents.get), named in the disclosure.
    public var frontmatterCount: Int
    /// Every key and value of the frontmatter, in file order, for the disclosure grid.
    public var frontmatterEntries: [Property]
    /// Why the frontmatter could not be read, when it could not.
    public var frontmatterProblem: String?

    /// The frontmatter keys that get a chip.
    public static let chipKeys = ["status", "tags", "supersedes", "last_verified", "created_by"]

    public var metaLine: String { metaParts.joined(separator: " \u{00B7} ") }
    public var hasProperties: Bool { frontmatterCount > 0 || !frontmatterEntries.isEmpty || frontmatterProblem != nil }

    public init(
        detail: DocumentDetail,
        frontmatter: RenderFrontmatter?,
        branch: String? = nil,
        formatting: ReaderFormatting = .init(),
        statements: ReaderSentenceModel.Inputs = .init(),
        wording: ReaderWording = .technical
    ) {
        let header = detail.header
        title = header.title
        path = detail.path
        intentFamily = DSIntentFamily(header.intent.family)
        intentSymbol = ReaderScreenText.intentSymbol(header.intent.intent)
        intentTitle = ReaderScreenText.intentTitle(header.intent.intent)

        let branchName = branch ?? detail.scope.name
        var parts: [String] = []
        switch wording {
        case .technical:
            parts.append(detail.path)
            if let branchName { parts.append(branchName) }
            locationHelp = nil
        case .plain:
            parts.append(Self.folderInWords(of: detail.path))
            locationHelp = Self.locationHelp(path: detail.path, branch: branchName)
        }
        let count = formatting.number(header.words)
        parts.append(header.words == 1
            ? String(localized: "reader.meta.word \(count)", table: "ReaderScreen", bundle: .module)
            : String(localized: "reader.meta.words \(count)", table: "ReaderScreen", bundle: .module))
        parts.append(String(localized: "reader.meta.minutes \(formatting.number(header.readingMinutes))", table: "ReaderScreen", bundle: .module))
        metaParts = parts

        lifecycle = DSLifecycle(header.lifecycle.lifecycle).map {
            Lifecycle(value: $0, title: ReaderScreenText.lifecycleTitle($0), isInferred: DSBasis(header.lifecycle.basis) != .observed)
        }
        tags = header.tags
        seal = Self.seal(detail.clocks.validity, formatting: formatting)
        sentence = ReaderSentenceModel(detail: detail, inputs: statements, verification: seal.text, formatting: formatting)

        authority = DSAuthority(header.authority).map {
            Authority(
                value: $0,
                isInferred: DSBasis(header.authority.basis) == .inferred,
                reason: header.authority.why.isEmpty ? nil : header.authority.why.map(\.text).joined(separator: "; "),
                successor: detail.provenance.supersededBy
            )
        }

        let entries = (frontmatter?.properties ?? []).map { Property(key: $0.key, value: $0.value) }
        frontmatterEntries = entries
        properties = Self.chipKeys.compactMap { key in entries.first { $0.key == key } }
        frontmatterCount = Int(header.frontmatterCount)
        frontmatterProblem = frontmatter?.error.map {
            String(localized: "reader.frontmatter.error \(Int($0.line))", table: "ReaderScreen", bundle: .module)
        }
    }

    /// The folder a document sits in, said as a person would: "In the “specs” folder", or "At the top of the project".
    public static func folderInWords(of path: String) -> String {
        let parts = path.split(separator: "/", omittingEmptySubsequences: true)
        guard parts.count > 1 else {
            return String(localized: "reader.meta.folder.top", table: "ReaderScreen", bundle: .module)
        }
        return String(localized: "reader.meta.folder \(String(parts[parts.count - 2]))", table: "ReaderScreen", bundle: .module)
    }

    /// What the reader window's subtitle says about where the document is: the raw path for the technical wording, the
    /// folder in words for the plain one (the full path stays in the header line's tooltip and the About tab).
    public static func windowSubtitle(path: String?, wording: ReaderWording) -> String {
        guard let path, !path.isEmpty else { return "" }
        return wording == .plain ? folderInWords(of: path) : path
    }

    /// "Full path: docs/specs/a.md · branch main": what the plain meta line leaves out, one hover away.
    static func locationHelp(path: String, branch: String?) -> String {
        guard let branch else {
            return String(localized: "reader.meta.help \(path)", table: "ReaderScreen", bundle: .module)
        }
        return String(localized: "reader.meta.help.branch \(path) \(branch)", table: "ReaderScreen", bundle: .module)
    }

    private static func seal(_ validity: ValidityInfo, formatting: ReaderFormatting) -> Seal {
        let mark = DSValidity(validity.state)
        guard let stamp = validity.verified else {
            return Seal(validity: mark, text: nil, reason: validity.reason)
        }
        let date = formatting.shortDate(stamp.verifiedAt)
        let commit = String(stamp.commit.prefix(7))
        let text = if stamp.by.isYou == true {
            String(localized: "reader.seal.verified \(date) \(commit)", table: "ReaderScreen", bundle: .module)
        } else {
            String(localized: "reader.seal.verifiedBy \(date) \(commit) \(stamp.by.name)", table: "ReaderScreen", bundle: .module)
        }
        return Seal(validity: mark, text: text, reason: validity.reason)
    }
}
