#if os(macOS)
    import AppKit
    import PlumbDesign

    /// The reader's find bar (b2-34): the native NSTextFinder over the whole rendered document, tables included.
    /// Read-only, so Replace never shows. Find Next and Find Previous, Use Selection for Find and Escape all act here;
    /// `FindCommandTarget` (the Edit menu) and the responder chain (⌘F, ⌘G, ⇧⌘G, ⌘E) reach the same methods.
    extension ReaderTextView {
        /// The reader on screen in `window` (the rendered text, or a Source or Changes view), if any.
        public static func visible(in window: NSWindow?) -> ReaderTextView? {
            func search(_ view: NSView) -> ReaderTextView? {
                if view.isHiddenOrHasHiddenAncestor { return nil }
                if let reader = view as? ReaderTextView { return reader }
                for sub in view.subviews {
                    if let found = search(sub) { return found }
                }
                return nil
            }
            return window?.contentView.flatMap(search)
        }

        /// There is text to search.
        public var canFind: Bool {
            textContentStorage.textStorage.map { $0.length > 0 } ?? false
        }

        public var isFindBarVisible: Bool { scrollView.isFindBarVisible }

        /// Find Next and Find Previous have something to step through.
        public var canStepFindMatches: Bool {
            canFind && (isFindBarVisible || !findString.isEmpty)
        }

        /// Use Selection for Find has a selection to take.
        public var canUseSelectionForFind: Bool {
            textView.selectedRange().length > 0
        }

        /// The find bar's current search text (the shared find pasteboard, as in every Mac app).
        public var findString: String {
            NSPasteboard(name: .find).string(forType: .string) ?? ""
        }

        /// What the bar's field says now (the pasteboard follows it a moment later).
        var currentFindString: String {
            isFindBarVisible ? (observedFindField?.stringValue ?? findString) : findString
        }

        /// Find…: opens the find bar over the text with the field ready (the selection, if any, is not taken; that is
        /// Use Selection for Find).
        public func showFindBar() {
            guard canFind else { return }
            textView.window?.makeFirstResponder(textView)
            performFindAction(.showFindInterface)
            observeFindField()
        }

        /// Esc, or the bar's close button.
        public func hideFindBar() {
            performFindAction(.hideFindInterface)
        }

        public func findNextMatch() {
            guard canStepFindMatches else { return }
            performFindAction(.nextMatch)
            announceMatches(stepping: true)
        }

        public func findPreviousMatch() {
            guard canStepFindMatches else { return }
            performFindAction(.previousMatch)
            announceMatches(stepping: true)
        }

        /// ⌘E: the selected text becomes the search text (the bar does not need to be open).
        public func useSelectionForFind() {
            guard canUseSelectionForFind else { return }
            performFindAction(.setSearchString)
            announceMatches(stepping: false)
        }

        /// Runs a native find action; the text view's responder methods and the menu route here.
        public func performFindAction(_ action: NSTextFinder.Action) {
            findClient.prepare()
            textFinder.performAction(action)
        }

        /// Whether the menu item for a find action is enabled.
        public func validateFindAction(_ action: NSTextFinder.Action) -> Bool {
            switch action {
            case .showFindInterface, .hideFindInterface: canFind
            case .nextMatch, .previousMatch: canStepFindMatches
            case .setSearchString: canUseSelectionForFind
            default: false
            }
        }

        // MARK: Searched text

        /// The installed text with each table's cells in place of its attachment.
        func makeFindText() -> ReaderFindText {
            guard let storage = textContentStorage.textStorage else { return ReaderFindText(text: "", tables: []) }
            var tables: [(location: Int, text: String)] = []
            storage.enumerateAttribute(.attachment, in: NSRange(location: 0, length: storage.length)) { value, range, _ in
                guard range.length == 1, let attachment = value as? ReaderTextAttachment, attachment.descriptor.kind == .table,
                      let model = (attachment.provider as? TableAttachmentProvider)?.model(for: attachment.descriptor) ?? attachment.descriptor.tableModel
                else { return }
                tables.append((range.location, ReaderFindText.tableText(header: model.header.map(\.plain), rows: model.rows.map { $0.map(\.plain) })))
            }
            return ReaderFindText(text: storage.string, tables: tables, hidden: Self.wrapMarkers(in: storage.string))
        }

        /// Where the code wrap markers are (`CodeWrap.breakCharacter`, a zero-width space): Find reads past them.
        static func wrapMarkers(in text: String) -> [Int] {
            let marker = String(CodeWrap.breakCharacter).utf16.first
            var found: [Int] = []
            for (offset, unit) in text.utf16.enumerated() where unit == marker {
                found.append(offset)
            }
            return found
        }

        /// The text changed (an install or an appended page): the next search reads the new text.
        func invalidateFindText() {
            findClient.invalidate()
            // While the find bar is open the next keystroke searches in the background, which can't build the text.
            if scrollView.isFindBarVisible { findClient.prepare() }
            textFinder.noteClientStringWillChange()
        }

        /// How many times the find bar's search text occurs in the document, tables included.
        public func findMatchCount(for needle: String? = nil) -> Int {
            findClient.matches(of: needle ?? currentFindString).count
        }

        // MARK: Geometry for the finder

        /// Every match of the search that is on screen gets the system's find highlight (b2-34), the current one on
        /// top of it as the selection. Drawn from the searched text, so tables and code are highlighted like prose.
        func drawFindHighlights(in dirtyRect: NSRect) {
            guard isFindBarVisible else { return }
            let needle = currentFindString
            guard !needle.isEmpty else { return }
            let visible = findClient.text.virtual(forReal: visibleInstalledRange())
            for match in findClient.matches(of: needle) where NSIntersectionRange(match, visible).length > 0 || match.length == 0 {
                for value in findClient.rects(forCharacterRange: match) ?? [] where value.rectValue.intersects(dirtyRect) {
                    NSTextFinder.drawIncrementalMatchHighlight(in: value.rectValue)
                }
            }
        }

        /// The text of the document that is on screen, as an installed range.
        func visibleInstalledRange() -> NSRange {
            guard let viewport = textLayoutManager.textViewportLayoutController.viewportRange else {
                return NSRange(location: 0, length: textContentStorage.textStorage?.length ?? 0)
            }
            let start = offset(of: viewport.location)
            return NSRange(location: start, length: offset(of: viewport.endLocation) - start)
        }

        /// The rectangles (text view coordinates) an installed range covers; laid out first, so a match far down the
        /// document has a place.
        func findRects(ofInstalled range: NSRange) -> [NSRect] {
            guard range.length > 0, let textRange = textRange(range.location ..< range.upperBound) else { return [] }
            textLayoutManager.ensureLayout(for: textRange)
            return segmentRects(of: range.location ..< range.upperBound)
        }

        /// Scrolls an installed range into view, a little above the middle so the match has text around it.
        func scrollFindMatchToVisible(_ range: NSRange) {
            let rects = findRects(ofInstalled: range)
            guard let rect = rects.first else {
                textView.scrollRangeToVisible(range)
                return
            }
            let visible = textView.visibleRect
            if visible.contains(rect) { return }
            let target = NSRect(x: visible.minX, y: rect.midY - visible.height * 0.4, width: visible.width, height: visible.height)
            textView.scrollToVisible(target)
        }

        // MARK: VoiceOver

        /// Says how many matches the search has ("3 matches", "No matches") after a search changes or steps.
        func announceMatches(stepping _: Bool) {
            let needle = currentFindString
            guard !needle.isEmpty else { return }
            let count = findMatchCount(for: needle)
            let message = ReaderFindText.announcement(count: count)
            NSAccessibility.post(
                element: textView, notification: .announcementRequested,
                userInfo: [.announcement: message, .priority: NSAccessibilityPriorityLevel.high.rawValue]
            )
        }

        /// The bar's search field tells nothing about a typed change, so its text changes are watched (once per field)
        /// and the count is announced when typing pauses.
        private func observeFindField() {
            guard let bar = scrollView.findBarView, let field = Self.searchField(in: bar), field !== observedFindField else { return }
            observedFindField = field
            findFieldObserver.map(NotificationCenter.default.removeObserver)
            findFieldObserver = NotificationCenter.default.addObserver(forName: NSControl.textDidChangeNotification, object: field, queue: .main) { [weak self] _ in
                MainActor.assumeIsolated {
                    self?.textView.needsDisplay = true
                    self?.scheduleCountAnnouncement()
                }
            }
        }

        private func scheduleCountAnnouncement() {
            findAnnouncement?.cancel()
            findAnnouncement = Task { @MainActor [weak self] in
                try? await Task.sleep(for: .milliseconds(600))
                guard !Task.isCancelled, let self else { return }
                // The field's text reaches the find pasteboard as the bar searches; read it from the field itself.
                textView.needsDisplay = true
                let typed = currentFindString
                let count = findMatchCount(for: typed)
                NSAccessibility.post(
                    element: textView, notification: .announcementRequested,
                    userInfo: [.announcement: ReaderFindText.announcement(count: count), .priority: NSAccessibilityPriorityLevel.high.rawValue]
                )
            }
        }

        private static func searchField(in view: NSView) -> NSSearchField? {
            if let field = view as? NSSearchField { return field }
            for sub in view.subviews {
                if let field = searchField(in: sub) { return field }
            }
            return nil
        }
    }

    extension ReaderFindText {
        /// What VoiceOver says for a search with `count` matches.
        static func announcement(count: Int) -> String {
            if count == 0 { return Bundle.module.localizedString(forKey: "find.announce.none", value: nil, table: "ReaderFind") }
            let format = Bundle.module.localizedString(forKey: "find.announce.matches %lld", value: nil, table: "ReaderFind")
            return String.localizedStringWithFormat(format, count)
        }
    }
#endif

    /// Edit > Find for a window that shows a reader (a reader window, or the reader in the main window): acts on the
    /// reader text on screen in the key window, whichever mode shows it. Find Next, Previous and Use Selection stay
    /// enabled while a reader is on screen (an open bar is not something the menu can watch), and do nothing without text.
    @MainActor
    public final class ReaderFindCommands: FindCommandTarget {
        public init() {}

        private var reader: ReaderTextView? { ReaderTextView.visible(in: NSApp.keyWindow) }
        public var canFind: Bool { reader?.canFind ?? true }
        public var canStepMatches: Bool { canFind }
        public var canUseSelectionForFind: Bool { canFind }
        public func showFind() { reader?.showFindBar() }
        public func findNext() { reader?.findNextMatch() }
        public func findPrevious() { reader?.findPreviousMatch() }
        public func useSelectionForFind() { reader?.useSelectionForFind() }
    }
