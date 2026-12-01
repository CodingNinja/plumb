import Foundation
import PlumbClient
import PlumbDesign

/// What the render tree says about the shape of the raw file, which is all Source mode may use to colour it (AM1 §7:
/// no markdown is parsed in Swift). It is read from a built RenderDocument: top-level block kinds and source ranges
/// (headings), the frontmatter range, the source ranges of link runs, and for code blocks the exact code text with
/// the token classes the core sent (recovered from the colours CodeBlockExtension gave the runs, so one table maps
/// class to colour). Source mode asks it three questions about a line: what block it sits in, which code line it is,
/// and which byte spans inside it are links or tokens.
public struct SourceStructure: Sendable, Equatable {
    /// What a whole line of the file is, according to the tree.
    public enum LineRole: Sendable, Equatable {
        case heading
        case frontmatter
        /// Inside a code block (the index is into `codeBlocks`): the fences and the code lines.
        case code(Int)
        /// A block with no special colour, or no block at all (a blank line between blocks).
        case plain
    }

    /// One top-level span of the file.
    public struct BlockSpan: Sendable, Equatable {
        public var range: Range<Int>
        public var role: LineRole
        public var sectionPath: [String]
        public var startLine: Int
        /// How many file lines the block covers (an end position at column 1 of a later line is that line's start).
        public var lineCount: Int
    }

    /// A code block with the exact code text and its token spans (UTF-8 offsets into `lines` joined with newlines).
    public struct CodeBlock: Sendable, Equatable {
        public struct Token: Sendable, Equatable {
            public var range: Range<Int>
            public var token: SyntaxToken
        }

        public var lines: [String]
        /// UTF-8 offset of each line in the code text.
        public var lineStarts: [Int]
        public var tokens: [Token]
    }

    /// A byte span of the file coloured as a link.
    public struct LinkSpan: Sendable, Equatable {
        public var range: Range<Int>
    }

    /// Top-level blocks and the frontmatter, in file order, not overlapping.
    public private(set) var blocks: [BlockSpan] = []
    public private(set) var codeBlocks: [CodeBlock] = []
    /// Link runs in file order.
    public private(set) var links: [LinkSpan] = []

    public init() {}

    /// Reads the structure from a built document (every page appended so far).
    public init(document: RenderDocument) {
        var spans: [BlockSpan] = []
        if let frontmatter = document.meta.frontmatter {
            spans.append(BlockSpan(
                range: Int(frontmatter.range.startOffset) ..< Int(frontmatter.range.endOffset),
                role: .frontmatter,
                sectionPath: [],
                startLine: Int(frontmatter.range.startLine),
                lineCount: Self.lineCount(of: frontmatter.range)
            ))
        }
        var found: [LinkSpan] = []
        for block in document.blocks {
            let range = Int(block.sourceRange.startOffset) ..< max(Int(block.sourceRange.startOffset), Int(block.sourceRange.endOffset))
            var role: LineRole = .plain
            switch block.kind {
            case .heading:
                role = .heading
            case .code:
                if let code = Self.codeBlock(of: block) {
                    codeBlocks.append(code)
                    role = .code(codeBlocks.count - 1)
                }
            default:
                break
            }
            spans.append(BlockSpan(
                range: range,
                role: role,
                sectionPath: block.sectionPath,
                startLine: Int(block.sourceRange.startLine),
                lineCount: Self.lineCount(of: block.sourceRange)
            ))
            if block.kind != .code {
                Self.collectLinks(in: block.text, into: &found)
            }
        }
        blocks = spans.filter { !$0.range.isEmpty }.sorted { $0.range.lowerBound < $1.range.lowerBound }
        links = found.sorted { $0.range.lowerBound < $1.range.lowerBound }
    }

    /// The block span holding a UTF-8 offset (binary search), nil between blocks.
    public func block(containingOffset offset: Int) -> BlockSpan? {
        var low = 0
        var high = blocks.count
        while low < high {
            let mid = (low + high) / 2
            if blocks[mid].range.upperBound <= offset {
                low = mid + 1
            } else {
                high = mid
            }
        }
        guard low < blocks.count, blocks[low].range.contains(offset) else { return nil }
        return blocks[low]
    }

    /// The link spans that intersect `range`, clipped to it.
    public func links(in range: Range<Int>) -> [Range<Int>] {
        var low = 0
        var high = links.count
        while low < high {
            let mid = (low + high) / 2
            if links[mid].range.upperBound <= range.lowerBound {
                low = mid + 1
            } else {
                high = mid
            }
        }
        var out: [Range<Int>] = []
        var index = low
        while index < links.count, links[index].range.lowerBound < range.upperBound {
            let clipped = max(links[index].range.lowerBound, range.lowerBound) ..< min(links[index].range.upperBound, range.upperBound)
            if !clipped.isEmpty {
                out.append(clipped)
            }
            index += 1
        }
        return out
    }

    // MARK: Reading a built document

    private static func lineCount(of range: SourceRange) -> Int {
        let last = range.endColumn == 1 && range.endLine > range.startLine ? range.endLine - 1 : range.endLine
        return Int(max(1, last - range.startLine + 1))
    }

    private static func collectLinks(in text: AttributedString, into links: inout [LinkSpan]) {
        for run in text.runs {
            guard run[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self] != nil,
                  let value = run[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self]
            else { continue }
            let span = Int(value.startOffset) ..< Int(value.endOffset)
            if span.isEmpty || links.last?.range == span {
                continue
            }
            links.append(LinkSpan(range: span))
        }
    }

    /// The code text of a built code block (what its paragraphs hold) and the token classes its run colours stand for.
    private static func codeBlock(of block: RenderDocument.Block) -> CodeBlock? {
        let text = block.text
        var string = String(text.characters)
        if string.hasSuffix("\n") {
            string.removeLast()
        }
        let lines = string.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        var starts: [Int] = []
        var offset = 0
        for line in lines {
            starts.append(offset)
            offset += line.utf8.count + 1
        }
        let palette: [(SyntaxToken, DSPlatformColor)] = [.keyword, .string, .number, .comment, .type, .function, .property].compactMap { token in
            CodeSyntax.color(for: token).map { (token, $0) }
        }
        var tokens: [CodeBlock.Token] = []
        var cursor = 0
        for run in text.runs {
            let length = String(text[run.range].characters).utf8.count
            defer { cursor += length }
            guard let color = run[PlatformAttributes.ForegroundColorAttribute.self],
                  let token = palette.first(where: { $0.1 == color })?.0,
                  length > 0
            else { continue }
            tokens.append(CodeBlock.Token(range: cursor ..< cursor + length, token: token))
        }
        return CodeBlock(lines: lines, lineStarts: starts, tokens: tokens)
    }
}
