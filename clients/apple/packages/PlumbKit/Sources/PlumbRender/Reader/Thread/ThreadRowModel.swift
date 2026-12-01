import Foundation
import PlumbClient
import PlumbDesign

/// One row of the Thread: a ranked file or symbol, its tier shown as a basis, a code peek and the paragraphs that
/// discuss it. Built from a documents.implementation item; the view only draws it.
struct ThreadRowModel: Identifiable, Equatable, Sendable {
    var id: String
    var rank: Int
    var isSymbol: Bool
    var title: String
    /// The path under a symbol's name, or the folder of a file.
    var detail: String?
    var path: String
    var symbol: String?
    var tier: RelationshipTier
    /// Tiers map 1:1 to bases (APP_DESIGN 4.1.1): direct observed, structural inferred, semantic hypothesis.
    var basis: DSBasis
    var peek: ThreadPeekLines?
    var changedSinceVerified: Bool
    var blockIDs: [String]
    /// The section group this row is drawn in, when the pane groups by section. A file or symbol that several sections
    /// discuss is one row per section; the group tells them apart.
    var groupID: String?
    /// The part of `blockIDs` that sits in that group's section: what its paragraph count says.
    var groupBlockIDs: [String]?

    init(_ item: ImplementationItem) {
        let isSymbol = item.targetKind == .symbol && item.symbol != nil
        self.isSymbol = isSymbol
        path = item.path
        symbol = item.symbol
        rank = Int(item.rank)
        id = "\(item.rank)|\(item.path)|\(item.symbol ?? "")"
        let name = (item.path as NSString).lastPathComponent
        let folder = (item.path as NSString).deletingLastPathComponent
        if isSymbol, let symbol = item.symbol {
            title = symbol
            detail = item.path
        } else {
            title = name.isEmpty ? item.path : name
            detail = folder.isEmpty ? nil : folder
        }
        tier = item.tier
        basis = item.tier.presentationBasis
        changedSinceVerified = !item.changedHunks.isEmpty
        blockIDs = item.blockIds
        if item.peek != nil || !item.changedHunks.isEmpty {
            peek = ThreadPeekLines(
                startLine: Int(item.peek?.startLine ?? 1), lines: item.peek?.lines, language: item.peek?.language,
                hunks: item.changedHunks, limit: ThreadPeekLines.paneLimit
            )
        }
    }

    /// What a list identifies the row by: the same file in two groups is two rows.
    var listID: String { groupID.map { "\($0)|\(id)" } ?? id }

    /// The row as drawn in one section's group: its paragraph count is that section's.
    func placed(in groupID: String, blocks: [String]) -> ThreadRowModel {
        var copy = self
        copy.groupID = groupID
        copy.groupBlockIDs = blocks
        return copy
    }

    /// Paragraphs that discuss it here (in the group's section, or the whole document when ungrouped).
    var mentionCount: Int { (groupBlockIDs ?? blockIDs).count }

    /// "3 paragraphs" (one: "1 paragraph"); nothing when the row has none.
    var mentionText: String? {
        switch mentionCount {
        case 0: nil
        case 1: ThreadText.string("row.mentions.one", "1 paragraph")
        default: ThreadText.format("row.mentions.other", "%d paragraphs", mentionCount)
        }
    }

    var kindWord: String {
        isSymbol ? ThreadText.string("row.kind.symbol", "symbol") : ThreadText.string("row.kind.file", "file")
    }

    /// The row as one VoiceOver sentence: "Symbol TrimGovernor in Sources/Trim.swift, direct, changed since verified, 3 paragraphs".
    var spokenLabel: String {
        [
            ThreadText.format("row.a11y.target", "%@ %@", kindWord, title),
            detail.map { ThreadText.format("row.a11y.in", "in %@", $0) },
            InspectorWords.tier(tier),
            changedSinceVerified ? ThreadText.string("row.changed", "Changed since verified") : nil,
            mentionText,
        ].compactMap(\.self).joined(separator: ", ")
    }
}
