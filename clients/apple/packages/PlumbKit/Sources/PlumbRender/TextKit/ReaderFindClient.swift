#if os(macOS)
    import AppKit
    import Synchronization

    /// The reader as the native find bar sees it (NSTextFinder): the searched text is the installed text with each
    /// table's cells in place of its attachment (ReaderFindText); every range the finder hands over or asks for goes
    /// through the mapping, so matches inside tables are found, counted, highlighted and scrolled to like the rest.
    ///
    /// NSTextFinder's incremental search reads the string (`string`, `stringLength()`, `string(at:…)`) on a background
    /// operation queue, so those three are nonisolated and read `searched`, a locked copy of the searched string that the
    /// main actor publishes whenever it builds `text`. Everything else is called on the main thread.
    @MainActor
    final class ReaderFindClient: NSObject, @preconcurrency NSTextFinderClient {
        weak var reader: ReaderTextView?
        private var cached: ReaderFindText? {
            didSet { searched.withLock { $0 = (cached?.string ?? "", cached?.length ?? 0) } }
        }

        /// The searched string, readable from the finder's background search (see the type's note).
        private nonisolated let searched = Mutex<(string: String, length: Int)>(("", 0))

        init(reader: ReaderTextView) {
            self.reader = reader
        }

        /// The installed text changed: the searched text is built again on the next search.
        func invalidate() {
            cached = nil
            cachedMatches = nil
        }

        /// Builds the searched text now, on the main actor, so the finder's background search reads the current text.
        func prepare() {
            _ = text
        }

        private var cachedMatches: (needle: String, ranges: [NSRange])?

        /// Every match of `needle` in the searched text (cached until the text changes or the needle does).
        func matches(of needle: String) -> [NSRange] {
            if let cachedMatches, cachedMatches.needle == needle { return cachedMatches.ranges }
            let ranges = text.matches(of: needle)
            cachedMatches = (needle, ranges)
            return ranges
        }

        var text: ReaderFindText {
            if let cached { return cached }
            let built = reader?.makeFindText() ?? ReaderFindText(text: "", tables: [])
            cached = built
            return built
        }

        private var textView: NSTextView? { reader?.nsTextView }

        // MARK: Capabilities (read-only: no Replace)

        var isSelectable: Bool { true }
        var allowsMultipleSelection: Bool { false }
        var isEditable: Bool { false }

        // MARK: The text

        nonisolated var string: String { searched.withLock { $0.string } }

        nonisolated func stringLength() -> Int { searched.withLock { $0.length } }

        nonisolated func string(at _: Int, effectiveRange outRange: NSRangePointer, endsWithSearchBoundary outFlag: UnsafeMutablePointer<ObjCBool>) -> String {
            let whole = searched.withLock { $0 }
            outRange.pointee = NSRange(location: 0, length: whole.length)
            outFlag.pointee = true
            return whole.string
        }

        // MARK: Selection

        var firstSelectedRange: NSRange {
            guard let textView else { return NSRange(location: 0, length: 0) }
            return text.virtual(forReal: textView.selectedRange())
        }

        var selectedRanges: [NSValue] {
            get { [NSValue(range: firstSelectedRange)] }
            set {
                guard let range = newValue.first?.rangeValue, let textView else { return }
                textView.setSelectedRange(text.real(forVirtual: range))
                textView.needsDisplay = true
            }
        }

        func scrollRangeToVisible(_ range: NSRange) {
            let real = text.real(forVirtual: range)
            reader?.scrollFindMatchToVisible(real)
        }

        // MARK: Replace (never: the reader is read-only)

        func shouldReplaceCharacters(inRanges _: [NSValue], with _: [String]) -> Bool { false }
        func replaceCharacters(in _: NSRange, with _: String) {}
        func didReplaceCharacters() {}

        // MARK: Drawing

        var contentView: NSView { textView ?? NSView() }

        func contentView(at _: Int, effectiveCharacterRange outRange: NSRangePointer) -> NSView {
            outRange.pointee = NSRange(location: 0, length: text.length)
            return contentView
        }

        var visibleCharacterRanges: [NSValue] {
            guard let reader else { return [] }
            return [NSValue(range: text.virtual(forReal: reader.visibleInstalledRange()))]
        }

        func rects(forCharacterRange range: NSRange) -> [NSValue]? {
            guard let reader else { return nil }
            var rects: [NSValue] = []
            for piece in text.pieces where NSIntersectionRange(piece.virtual, range).length > 0 {
                let overlap = NSIntersectionRange(piece.virtual, range)
                let real = piece.isTable ? piece.real : NSRange(location: piece.real.location + (overlap.location - piece.virtual.location), length: overlap.length)
                rects += reader.findRects(ofInstalled: real).map { NSValue(rect: $0) }
            }
            return rects
        }

        func drawCharacters(in range: NSRange, forContentView view: NSView) {
            guard let reader, let textView, view === textView else { return }
            let real = text.real(forVirtual: range)
            guard let storage = textView.textStorage, NSMaxRange(real) <= storage.length, real.length > 0 else { return }
            let rects = reader.findRects(ofInstalled: real)
            guard let first = rects.first else { return }
            storage.attributedSubstring(from: real).draw(at: first.origin)
        }
    }
#endif
