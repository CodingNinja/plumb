#if os(macOS)
    import AppKit
    import PlumbDesign
    import SwiftUI

    /// Why a prepared text could not be installed.
    public enum ReaderInstallError: Error, Sendable, Equatable {
        /// The prepared text belongs to another document than the one passed with it.
        case documentMismatch
        /// The prepared text appends pages, but the view holds another document, context or block count.
        case staleAppend
    }

    /// The macOS reading surface (APP_DESIGN §10.3): a TextKit 2 NSTextView in a scroll view, read-only, selectable and
    /// findable (NSTextFinder), laid out in the reader column (§5.3.2) on bg.reader or bg.readerArchival.
    ///
    /// RenderDocuments install into NSTextContentStorage on the main actor; the bridging to NSAttributedString runs off
    /// it (ReaderInstallableText). Overlays are rendering attributes on the NSTextLayoutManager and toggle without
    /// re-installing; decorations draw per layout fragment; attachments are hosted by view providers. Nothing here
    /// animates, so background work never moves the reading surface (§5.9); callers apply staged updates in
    /// `onScrollStop`.
    public final class ReaderTextView: NSView {
        /// The reader's idiom (side padding).
        public let idiom: ReaderColumnLayout.Idiom
        public let scrollView: NSScrollView
        let textView: ReaderNSTextView
        let surface = ReaderSurface()
        public let textContentStorage: NSTextContentStorage
        public let textLayoutManager: NSTextLayoutManager
        private let container: ReaderTextContainer
        private let layoutDelegate = ReaderLayoutDelegate()
        /// The native find bar (b2-34): NSTextFinder over `findClient`, which reads tables as well as text.
        let textFinder = NSTextFinder()
        private(set) lazy var findClient = ReaderFindClient(reader: self)
        var observedFindField: NSSearchField?
        var findFieldObserver: (any NSObjectProtocol)?
        var findAnnouncement: Task<Void, Never>?

        /// The installed document (nil until the first install).
        public private(set) var document: RenderDocument?
        public private(set) var context: RenderContext = .standard
        /// Blocks of `document` in the text storage.
        public private(set) var installedBlocks = 0
        public private(set) var columnLayout: ReaderColumnLayout

        /// Block builders are RenderService's; the view uses the attachment providers and decorations.
        public var extensions: RenderExtensions {
            didSet {
                surface.update { $0.decorations = extensions.decorations }
                redrawDecorations()
            }
        }

        public var overlayStyle: any ReaderOverlayStyling = ReaderOverlayStyle.standard {
            didSet { applyOverlays() }
        }

        public private(set) var overlays: [RenderOverlay] = []

        /// Extra context menu items for the point of a right click (a code block adds its own).
        /// The code block under a scroll event that scrolls sideways, if any (tables route their own events).
        var sidewaysScrollTarget: ((NSEvent) -> SidewaysScrollTarget?)?

        var contextMenuProvider: ((NSEvent) -> [NSMenuItem])?
        /// VoiceOver actions the reader's blocks add to the text (a code block's Copy: audit ENG-12).
        var accessibilityActionsProvider: (() -> [NSAccessibilityCustomAction])?
        /// Copies the code block holding the selection; false when the selection is not in one.
        var copyCodeAtSelection: (() -> Bool)?

        /// A click on a link that goes somewhere else (a document, a source file, a web address): the host opens it
        /// (APP_DESIGN 4.5.9, 10.5). Scrolling to a heading or footnote of this document and the notice of a broken link
        /// are the view's own.
        public var onLinkActivated: (@MainActor (ReaderLinkClick) -> Void)?
        /// A link to a missing file that has a likely match was clicked, rested on, or asked about by VoiceOver: the host
        /// shows the choices or opens the likely file (ReaderLinkProbable). Without a host the plain notice shows.
        public var onProbableLink: (@MainActor (ReaderLinkClick, ReaderProbableRequest) -> Void)?
        /// Waits out the tooltip delay over a probable link before its choices show (ReaderTextView+Links).
        var probableHoverTask: Task<Void, Never>?
        /// What Copy Link copies for a link; nil falls back to the address or repository path (`ReaderLinkAction.copyText`).
        public var linkCopyText: (@MainActor (ReaderLinkClick) -> String?)?
        /// The tooltips of the links in view, by the tag AppKit hands back (ReaderNSTextView.resetCursorRects).
        var linkTips: [String] = []
        /// The link under the pointer (drawn with a soft tint) and the one the keyboard is on (drawn with a focus ring).
        var hoveredLink: PeekHit?
        var focusedLink: PeekHit?

        /// The accessibility switches decorations draw with (from the system by default; snapshot tests set them).
        public var dsAppearance: DSAppearance {
            didSet {
                surface.update { $0.appearance = dsAppearance }
                redrawDecorations()
            }
        }

        /// Consulted by the text view's `accessibilityCustomRotors()` override (m6b-25 implements it).
        public var accessibilityRotorProvider: (any ReaderAccessibilityRotorProviding)?

        /// Called when scrolling has stopped, with the reading position (the top visible source offset). Staged
        /// updates are applied here, so the text never moves while the reader is reading.
        public var onScrollStop: (@MainActor (Int) -> Void)?

        /// Return or Enter with no modifiers, while the text view has the keyboard focus: true when the handler acted
        /// (ReaderGutter opens the focused pin's evidence card), false to let the text view handle the key.
        public var onReturnKey: (@MainActor () -> Bool)?

        /// How long the view waits after the last scroll movement before it calls `onScrollStop`.
        public static let scrollStopDelay: Duration = .milliseconds(150)
        /// Space above the first block and below the last.
        public static let verticalInset: CGFloat = DS.Space.xxl

        /// Posted (object: the view) when a reader text view joins a window, so a host that hooks the view (links, pins,
        /// peeks) hooks the one on screen even when SwiftUI made it after the host last looked.
        public static let didAttachNotification = Notification.Name("PlumbRender.ReaderTextView.didAttach")

        override public func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if window != nil {
                NotificationCenter.default.post(name: Self.didAttachNotification, object: self)
            }
        }

        private var installGeneration = 0
        private var appliedRenderingKeys: Set<NSAttributedString.Key> = []
        private var scrollStopTask: Task<Void, Never>?
        private var accessories: [String: Accessory] = [:]
        /// The popovers open over the text (ReaderTextView+Popover).
        var popovers: [String: ReaderPopover] = [:]
        /// When a transient popover last closed on its own (a click elsewhere), by id: the click on its pin that closed it
        /// must not open it again.
        var popoverClosedAt: [String: ContinuousClock.Instant] = [:]
        var now: () -> ContinuousClock.Instant = { .now }
        /// The installed range tinted for a finding's evidence, and what watches for the user moving on (ReaderTextView+Evidence).
        var evidenceRange: Range<Int>?
        var evidenceSelectionObserver: (any NSObjectProtocol)?
        /// Called when the evidence mark goes because the user selected something or scrolled away.
        public var onEvidenceDismissed: (@MainActor () -> Void)?

        public init(frame: CGRect = .zero, extensions: RenderExtensions = .none, idiom: ReaderColumnLayout.Idiom = .mac) {
            self.idiom = idiom
            self.extensions = extensions
            let workspace = NSWorkspace.shared
            dsAppearance = DSAppearance(
                reduceMotion: MotionPolicy.current.reduces,
                reduceTransparency: workspace.accessibilityDisplayShouldReduceTransparency,
                increaseContrast: workspace.accessibilityDisplayShouldIncreaseContrast,
                differentiateWithoutColor: workspace.accessibilityDisplayShouldDifferentiateWithoutColor
            )
            columnLayout = ReaderColumnLayout(width: 0, idiom: idiom)
            container = ReaderTextContainer(surface: surface)
            textLayoutManager = NSTextLayoutManager()
            textContentStorage = NSTextContentStorage()
            textLayoutManager.textContainer = container
            textContentStorage.addTextLayoutManager(textLayoutManager)
            textContentStorage.primaryTextLayoutManager = textLayoutManager
            textView = ReaderNSTextView(frame: CGRect(origin: .zero, size: frame.size), textContainer: container)
            scrollView = NSScrollView(frame: CGRect(origin: .zero, size: frame.size))
            super.init(frame: frame)
            textLayoutManager.delegate = layoutDelegate
            // TextKit 2 only: `layoutManager` is never touched (it would fall back to TextKit 1).
            precondition(textView.textLayoutManager === textLayoutManager, "the reader must stay on TextKit 2")
            surface.update {
                $0.decorations = extensions.decorations
                $0.appearance = dsAppearance
            }
            configureTextView()
            configureScrollView()
            configureFinder()
            addSubview(scrollView)
            applyBackground()
            updateColumn()
        }

        /// The reader is built in code.
        required init?(coder _: NSCoder) {
            nil
        }

        private func configureTextView() {
            textView.reader = self
            textView.isEditable = false
            textView.isSelectable = true
            textView.isRichText = true
            textView.allowsUndo = false
            // Find is the reader's own NSTextFinder (configureFinder), which also searches tables.
            textView.usesFindBar = false
            textView.drawsBackground = true
            textView.isVerticallyResizable = true
            textView.isHorizontallyResizable = false
            textView.autoresizingMask = [.width]
            textView.minSize = .zero
            textView.maxSize = CGSize(width: CGFloat.greatestFiniteMagnitude, height: CGFloat.greatestFiniteMagnitude)
        }

        private func configureFinder() {
            textFinder.client = findClient
            textFinder.findBarContainer = scrollView
            textFinder.isIncrementalSearchingEnabled = true
            textFinder.incrementalSearchingShouldDimContentView = false
        }

        private func configureScrollView() {
            scrollView.autoresizingMask = [.width, .height]
            scrollView.hasVerticalScroller = true
            scrollView.hasHorizontalScroller = false
            scrollView.drawsBackground = true
            scrollView.documentView = textView
            scrollView.contentView.postsBoundsChangedNotifications = true
            NotificationCenter.default.addObserver(
                self,
                selector: #selector(clipViewBoundsDidChange(_:)),
                name: NSView.boundsDidChangeNotification,
                object: scrollView.contentView
            )
            // Differentiate Without Colour adds shape cues to the overlay tints (ReaderOverlayStyle): redraw them when
            // it changes.
            NSWorkspace.shared.notificationCenter.addObserver(
                self,
                selector: #selector(accessibilityDisplayOptionsDidChange(_:)),
                name: NSWorkspace.accessibilityDisplayOptionsDidChangeNotification,
                object: nil
            )
        }

        @objc private func accessibilityDisplayOptionsDidChange(_: Notification) {
            applyOverlays()
        }

        /// The NSTextView (for find, selection and accessibility; its `layoutManager` must never be read).
        public var nsTextView: NSTextView { textView }

        public var backgroundColor: NSColor { context.archival ? NSColor.ds.bgReaderArchival : NSColor.ds.bgReader }

        // MARK: Layout

        override public func layout() {
            super.layout()
            scrollView.frame = bounds
            updateColumn()
        }

        override public func resizeSubviews(withOldSize oldSize: NSSize) {
            super.resizeSubviews(withOldSize: oldSize)
            updateColumn()
        }

        private func updateColumn() {
            let layout = ReaderColumnLayout(width: scrollView.contentSize.width, context: context, idiom: idiom)
            guard layout != columnLayout || container.size.width != layout.measure else {
                return
            }
            let measureChanged = layout.measure != columnLayout.measure
            let wideChanged = layout.wideMeasure != columnLayout.wideMeasure || layout.wideMinX - layout.columnMinX != columnLayout.wideMinX - columnLayout.columnMinX
            columnLayout = layout
            surface.update { $0.layout = layout }
            textView.textContainerInset = CGSize(width: layout.columnMinX, height: Self.verticalInset)
            container.size = CGSize(width: layout.measure, height: CGFloat.greatestFiniteMagnitude)
            if wideChanged && !measureChanged {
                // A resize that moves only the wide measure leaves the container size alone, so nothing else would
                // re-measure the block attachments or re-place their hosts.
                textLayoutManager.invalidateLayout(for: textLayoutManager.documentRange)
            }
            if wideChanged {
                for host in Self.attachmentHosts(in: textView) {
                    host.needsLayout = true
                }
            }
            if measureChanged {
                for id in accessories.keys {
                    remeasureAccessory(id)
                }
            }
            positionAccessories()
            repositionPopovers()
        }

        private static func attachmentHosts(in view: NSView) -> [ReaderAttachmentHostView] {
            view.subviews.flatMap { sub in
                (sub as? ReaderAttachmentHostView).map { [$0] } ?? attachmentHosts(in: sub)
            }
        }

        /// Lays out the text in the visible rect now (first paint), instead of at the next display pass.
        public func layoutViewport() {
            textLayoutManager.textViewportLayoutController.layoutViewport()
        }

        // MARK: Installing

        /// Installs `document`: pages appended since the last install of the same document and context are added
        /// below the installed text; anything else replaces it. The bridging runs off the main actor; an install
        /// superseded by a later one while bridging is dropped.
        public func install(_ document: RenderDocument, context: RenderContext) async throws {
            installGeneration += 1
            let generation = installGeneration
            let first = appendableBlock(for: document, context: context) ?? 0
            let prepared = try await ReaderInstallableText.prepared(document, fromBlock: first, context: context, extensions: extensions)
            guard generation == installGeneration else {
                return
            }
            try install(prepared, document: document)
        }

        /// Installs a prepared text on the main actor (the only main-actor work of an install).
        public func install(_ prepared: ReaderInstallableText, document: RenderDocument) throws(ReaderInstallError) {
            guard prepared.documentID == document.id else {
                throw .documentMismatch
            }
            guard let storage = textContentStorage.textStorage else {
                return
            }
            var keptAccessories: [(id: String, blockID: String, content: AnyView)] = []
            if prepared.firstBlock > 0 {
                guard appendableBlock(for: document, context: prepared.context) == prepared.firstBlock else {
                    throw .staleAppend
                }
                textContentStorage.performEditingTransaction {
                    storage.append(prepared.text)
                }
            } else {
                let sameDocument = self.document?.id == document.id
                // The same document installed again (a refresh) keeps the cards that are open: they go back under their blocks.
                if sameDocument {
                    keptAccessories = accessories.map { ($0.key, $0.value.blockID, $0.value.content) }
                }
                removeAllAccessories()
                textContentStorage.performEditingTransaction {
                    storage.setAttributedString(prepared.text)
                }
                if !sameDocument {
                    closeAllPopovers()
                    hoveredLink = nil
                    focusedLink = nil
                    evidenceRange = nil
                    overlays = []
                    scrollView.contentView.scroll(to: .zero)
                    scrollView.reflectScrolledClipView(scrollView.contentView)
                }
            }
            self.document = document
            installedBlocks = prepared.endBlock
            invalidateFindText()
            for kept in keptAccessories {
                _ = insertAccessory(kept.content, id: kept.id, below: kept.blockID)
            }
            if context != prepared.context {
                context = prepared.context
                surface.update { $0.context = prepared.context }
                applyBackground()
                updateColumn()
            }
            applyOverlays()
            repositionPopovers()
            invalidateLinkAffordances()
            refreshPointerCursor()
        }

        /// The block index an install of `document` can append from, when the view holds a prefix of it.
        private func appendableBlock(for document: RenderDocument, context: RenderContext) -> Int? {
            guard let installed = self.document, installed.id == document.id, context == self.context, installedBlocks > 0,
                  installedBlocks <= document.blocks.count, textContentStorage.textStorage?.length == document.blocks[installedBlocks - 1].renderedRange.upperBound
            else {
                return nil
            }
            return installedBlocks
        }

        private func applyBackground() {
            textView.backgroundColor = backgroundColor
            scrollView.backgroundColor = backgroundColor
        }

        // MARK: Overlays

        /// Shows `overlays` (claims lens, search hits, diff highlights, gutter markers) as rendering attributes and
        /// decoration input, without touching the installed text.
        public func setOverlays(_ overlays: [RenderOverlay]) {
            self.overlays = overlays
            applyOverlays()
        }

        /// Draw order: later overlays win where they overlap, so the current search hit goes last.
        private static func drawOrder(_ overlay: RenderOverlay) -> Int {
            switch overlay.state {
            case .reference: 0
            case .claim: 1
            case .finding: 2
            case .diffHighlight: 3
            case let .searchHit(current): current ? 5 : 4
            }
        }

        private func applyOverlays() {
            let full = textLayoutManager.documentRange
            for key in appliedRenderingKeys {
                textLayoutManager.removeRenderingAttribute(key, for: full)
            }
            appliedRenderingKeys = []
            var byBlock: [String: [ReaderSurface.PlacedOverlay]] = [:]
            if let document {
                let ordered = overlays.enumerated().sorted { lhs, rhs in
                    let left = Self.drawOrder(lhs.element), right = Self.drawOrder(rhs.element)
                    return left == right ? lhs.offset < rhs.offset : left < right
                }
                for overlay in ordered.map(\.element) {
                    let rendered = document.sourceMap.renderedRange(forSource: overlay.sourceRange)
                    if let blockID = document.block(for: overlay)?.id ?? rendered.flatMap({ block(containing: $0.lowerBound, in: document)?.id }) {
                        byBlock[blockID, default: []].append(ReaderSurface.PlacedOverlay(overlay: overlay, renderedRange: rendered))
                    }
                    let marked = rendered ?? document.block(for: overlay)?.renderedRange
                    if let marked, let range = textRange(marked) {
                        // Changing rendering attributes redraws the fragments they cover, so overlays that only the
                        // gutter draws (no style attributes) still repaint their fragments, and only those.
                        textLayoutManager.addRenderingAttribute(Self.overlayMarkerKey, value: overlay.id, for: range)
                        appliedRenderingKeys.insert(Self.overlayMarkerKey)
                    }
                    guard let rendered, let attributes = overlayStyle.renderingAttributes(for: overlay), let range = textRange(rendered) else {
                        continue
                    }
                    for (key, value) in attributes {
                        textLayoutManager.addRenderingAttribute(key, value: value, for: range)
                        appliedRenderingKeys.insert(key)
                    }
                }
            }
            surface.update { $0.overlaysByBlock = byBlock }
            reapplyEvidenceTint()
            applyLinkHoverUnderline()
        }

        /// Puts back what the overlays draw in `range` (their rendering attributes), after something else drew there and let go
        /// (the hover underline of a link).
        func restoreOverlayStyle(in range: Range<Int>) {
            guard let document else { return }
            let ordered = overlays.enumerated().sorted { lhs, rhs in
                let left = Self.drawOrder(lhs.element), right = Self.drawOrder(rhs.element)
                return left == right ? lhs.offset < rhs.offset : left < right
            }
            for overlay in ordered.map(\.element) {
                guard let rendered = document.sourceMap.renderedRange(forSource: overlay.sourceRange), rendered.overlaps(range),
                      let attributes = overlayStyle.renderingAttributes(for: overlay), let textRange = textRange(rendered)
                else { continue }
                for (key, value) in attributes {
                    textLayoutManager.addRenderingAttribute(key, value: value, for: textRange)
                    appliedRenderingKeys.insert(key)
                }
            }
        }

        /// A rendering attribute that draws nothing; it marks the ranges overlays cover.
        static let overlayMarkerKey = NSAttributedString.Key("plumb.overlay")

        /// Decorations or their appearance changed: every fragment draws again (a user or system setting change, never
        /// background work).
        private func redrawDecorations() {
            textLayoutManager.invalidateLayout(for: textLayoutManager.documentRange)
            textView.needsDisplay = true
        }

        // MARK: Offsets

        /// The TextKit range of an installed (UTF-16) range.
        public func textRange(_ range: Range<Int>) -> NSTextRange? {
            let start = textContentStorage.documentRange.location
            guard let lower = textContentStorage.location(start, offsetBy: range.lowerBound),
                  let upper = textContentStorage.location(lower, offsetBy: range.count)
            else {
                return nil
            }
            return NSTextRange(location: lower, end: upper)
        }

        func offset(of location: any NSTextLocation) -> Int {
            textContentStorage.offset(from: textContentStorage.documentRange.location, to: location)
        }

        /// The block whose installed range holds `offset` (binary search; blocks are in installed order).
        public func block(containing offset: Int, in document: RenderDocument) -> RenderDocument.Block? {
            let blocks = document.blocks
            var low = 0, high = blocks.count
            while low < high {
                let mid = (low + high) / 2
                if blocks[mid].renderedRange.upperBound <= offset {
                    low = mid + 1
                } else {
                    high = mid
                }
            }
            return low < blocks.count && blocks[low].renderedRange.contains(offset) ? blocks[low] : nil
        }

        // MARK: Scrolling and reading position

        /// Scrolls the block an anchor slug points at to the top. False when its page is not installed yet.
        @discardableResult
        public func scrollTo(anchor slug: String) -> Bool {
            guard let block = document?.block(anchor: slug), block.renderedRange.upperBound <= installedLength else {
                return false
            }
            return scrollTo(renderedOffset: block.renderedRange.lowerBound)
        }

        /// Scrolls the text at a UTF-8 source offset to the top. False when it is not installed yet.
        @discardableResult
        public func scrollTo(sourceOffset: Int) -> Bool {
            guard let rendered = document?.renderedOffset(forSourceOffset: sourceOffset), rendered <= installedLength else {
                return false
            }
            return scrollTo(renderedOffset: rendered)
        }

        /// Scrolls the line holding an installed (UTF-16) offset to the top of the visible rect.
        @discardableResult
        public func scrollTo(renderedOffset: Int) -> Bool {
            guard let range = textRange(min(renderedOffset, installedLength) ..< min(renderedOffset, installedLength)) else {
                return false
            }
            let location = range.location
            textLayoutManager.textViewportLayoutController.relocateViewport(to: location)
            textLayoutManager.ensureLayout(for: NSTextRange(location: location))
            guard let fragment = textLayoutManager.textLayoutFragment(for: location) else {
                return false
            }
            let inFragment = offset(of: location) - offset(of: fragment.rangeInElement.location)
            let line = fragment.textLineFragments.first { $0.characterRange.upperBound > inFragment } ?? fragment.textLineFragments.last
            let lineTop = fragment.layoutFragmentFrame.minY + (line?.typographicBounds.minY ?? 0)
            scrollView.contentView.scroll(to: CGPoint(x: 0, y: max(0, lineTop + textView.textContainerOrigin.y)))
            scrollView.reflectScrolledClipView(scrollView.contentView)
            layoutViewport()
            positionAccessories()
            return true
        }

        var installedLength: Int { textContentStorage.textStorage?.length ?? 0 }

        /// The UTF-8 source offset of the first line at the top of the visible rect (0 before anything is installed).
        /// Setting it scrolls that offset to the top.
        public var readingPosition: Int {
            get { topVisibleSourceOffset() ?? 0 }
            set { scrollTo(sourceOffset: newValue) }
        }

        private func topVisibleSourceOffset() -> Int? {
            guard let document else {
                return nil
            }
            let top = max(0, scrollView.contentView.bounds.minY - textView.textContainerOrigin.y)
            guard let fragment = textLayoutManager.textLayoutFragment(for: CGPoint(x: 0, y: top)) else {
                return nil
            }
            var rendered = offset(of: fragment.rangeInElement.location)
            if let line = fragment.textLineFragments.first(where: { fragment.layoutFragmentFrame.minY + $0.typographicBounds.maxY > top }) {
                rendered += line.characterRange.location
            }
            return sourceOffset(atOrAfter: rendered, in: document)
        }

        /// The source offset at or just after an installed offset: separators and attachment characters have none,
        /// so it looks a little further, then falls back to the block's start.
        private func sourceOffset(atOrAfter rendered: Int, in document: RenderDocument) -> Int? {
            let block = block(containing: rendered, in: document)
            let limit = block?.renderedRange.upperBound ?? min(document.renderedLength, rendered + 1)
            var offset = rendered
            while offset < limit {
                if let source = document.sourceMap.sourceOffset(forRenderedOffset: offset) {
                    return source
                }
                offset += 1
            }
            return block.map { Int($0.sourceRange.startOffset) }
        }

        @objc private func clipViewBoundsDidChange(_: Notification) {
            refreshPointerCursor()
            scrollStopTask?.cancel()
            scrollStopTask = Task { @MainActor [weak self] in
                try? await Task.sleep(for: Self.scrollStopDelay)
                guard !Task.isCancelled, let self else {
                    return
                }
                scrollDidStop()
            }
        }

        private func scrollDidStop() {
            positionAccessories()
            repositionPopovers()
            dismissEvidenceIfScrolledAway()
            invalidateLinkAffordances()
            refreshPointerCursor()
            onScrollStop?(readingPosition)
        }

        // MARK: Inline accessories

        /// A hosting view that says when its content's size changed (a card that finished loading is taller than its loading line).
        final class AccessoryHostingView: NSHostingView<AnyView> {
            var onSizeChange: (() -> Void)?

            override func invalidateIntrinsicContentSize() {
                super.invalidateIntrinsicContentSize()
                onSizeChange?()
            }
        }

        private struct Accessory {
            var blockID: String
            var host: AccessoryHostingView
            var content: AnyView
            /// The block's last paragraph, whose spacing makes room for the accessory.
            var paragraph: NSRange
            var originalStyle: NSParagraphStyle
            var height: CGFloat
        }

        /// The ids of the accessories shown.
        public var accessoryIDs: [String] { accessories.keys.sorted() }

        /// The accessory's view, for tests and focus.
        public func accessoryView(id: String) -> NSView? {
            accessories[id]?.host
        }

        /// Shows a SwiftUI view below a block, the column's width (m6b-22's evidence card unfolds here). The block's last
        /// paragraph gets the room as paragraph spacing, so no character is inserted and every offset stays valid. One
        /// accessory per block: inserting another below the same block replaces it. False when the block is not installed.
        @discardableResult
        public func insertAccessory(_ content: some View, id: String, below blockID: String) -> Bool {
            removeAccessory(id: id)
            for (other, accessory) in accessories where accessory.blockID == blockID {
                removeAccessory(id: other)
            }
            guard let block = document?.block(id: blockID), let storage = textContentStorage.textStorage,
                  !block.renderedRange.isEmpty, block.renderedRange.upperBound <= storage.length
            else {
                return false
            }
            let paragraph = (storage.string as NSString).paragraphRange(for: NSRange(location: block.renderedRange.upperBound - 1, length: 0))
            let original = storage.attribute(.paragraphStyle, at: paragraph.location, effectiveRange: nil) as? NSParagraphStyle ?? .default
            let erased = AnyView(content)
            let host = AccessoryHostingView(rootView: erased)
            host.sizingOptions = [.intrinsicContentSize]
            host.onSizeChange = { [weak self] in
                DispatchQueue.main.async { self?.accessoryContentChanged(id) }
            }
            accessories[id] = Accessory(blockID: blockID, host: host, content: erased, paragraph: paragraph, originalStyle: original, height: 0)
            textView.addSubview(host)
            remeasureAccessory(id)
            positionAccessories()
            return true
        }

        /// The accessory views (evidence cards) in page order, for the text view's accessibility children: NSTextView
        /// lists no subviews there, so without this VoiceOver and UI tests could not reach a card's actions.
        var accessoryViews: [NSView] {
            accessories.values.map(\.host).sorted { $0.frame.minY < $1.frame.minY }
        }

        /// Removes an accessory and gives its block its own spacing back.
        public func removeAccessory(id: String) {
            guard let accessory = accessories.removeValue(forKey: id) else {
                return
            }
            accessory.host.removeFromSuperview()
            setParagraphStyle(accessory.originalStyle, for: accessory.paragraph)
            positionAccessories()
        }

        /// Drops every accessory without touching the text (the text they widened is being replaced).
        private func removeAllAccessories() {
            for accessory in accessories.values {
                accessory.host.removeFromSuperview()
            }
            accessories = [:]
        }

        /// The accessory's content changed size: make room for the new height.
        private func accessoryContentChanged(_ id: String) {
            guard let old = accessories[id]?.height else {
                return
            }
            remeasureAccessory(id)
            if accessories[id]?.height != old {
                positionAccessories()
            }
        }

        /// Measures the accessory at the column's width and widens its block's spacing to fit it.
        private func remeasureAccessory(_ id: String) {
            guard var accessory = accessories[id] else {
                return
            }
            accessory.host.frame.size.width = columnLayout.measure
            // Height for the column's width: `fittingSize` ignores the width just set and measures unwrapped text, so a
            // card with wrapping lines would draw taller than the room made for it.
            let proposal = CGSize(width: columnLayout.measure, height: .greatestFiniteMagnitude)
            accessory.height = NSHostingController(rootView: accessory.content).sizeThatFits(in: proposal).height.rounded(.up)
            accessories[id] = accessory
            guard let style = accessory.originalStyle.mutableCopy() as? NSMutableParagraphStyle else {
                return
            }
            style.paragraphSpacing = accessory.originalStyle.paragraphSpacing * 2 + accessory.height
            setParagraphStyle(style, for: accessory.paragraph)
        }

        private func setParagraphStyle(_ style: NSParagraphStyle, for paragraph: NSRange) {
            guard let storage = textContentStorage.textStorage, NSMaxRange(paragraph) <= storage.length else {
                return
            }
            keepingScrollPosition {
                textContentStorage.performEditingTransaction {
                    storage.addAttribute(.paragraphStyle, value: style, range: paragraph)
                }
                applyOverlays()
            }
        }

        /// Runs a change that re-lays the text out and puts the visible text back where it was: the fragment at the top of
        /// the visible rect keeps its distance from the top. Without it, a height change above the viewport (or a re-measured
        /// table, whose estimated height differs from its laid-out height) shifts what the reader is looking at.
        func keepingScrollPosition(_ change: () -> Void) {
            let clip = scrollView.contentView
            let originY = clip.bounds.minY
            let top = max(0, originY - textView.textContainerOrigin.y)
            guard originY > 0, let fragment = textLayoutManager.textLayoutFragment(for: CGPoint(x: 0, y: top)) else {
                change()
                return
            }
            let location = fragment.rangeInElement.location
            let distance = top - fragment.layoutFragmentFrame.minY
            change()
            // Where the anchor is now depends on every paragraph above it; lay those out (a fragment never laid out has an
            // estimated height, which is what made the page jump when it was finally measured).
            if let above = NSTextRange(location: textLayoutManager.documentRange.location, end: location) {
                textLayoutManager.ensureLayout(for: above)
            }
            textLayoutManager.ensureLayout(for: NSTextRange(location: location))
            // The fragments below the edit take their new positions when the viewport is laid out.
            layoutViewport()
            guard let moved = textLayoutManager.textLayoutFragment(for: location) else { return }
            let wanted = moved.layoutFragmentFrame.minY + distance + textView.textContainerOrigin.y
            if abs(wanted - clip.bounds.minY) > 0.5 {
                clip.scroll(to: CGPoint(x: clip.bounds.minX, y: wanted))
                scrollView.reflectScrolledClipView(clip)
            }
        }

        /// Places each accessory just below its block's last line, after the block's own spacing.
        private func positionAccessories() {
            for accessory in accessories.values {
                guard let range = textRange(accessory.paragraph.location ..< NSMaxRange(accessory.paragraph)) else {
                    continue
                }
                textLayoutManager.ensureLayout(for: range)
                guard let fragment = textLayoutManager.textLayoutFragment(for: range.location) else {
                    continue
                }
                let lastLine = fragment.textLineFragments.last?.typographicBounds.maxY ?? fragment.layoutFragmentFrame.height
                let y = fragment.layoutFragmentFrame.minY + lastLine + accessory.originalStyle.paragraphSpacing
                let origin = textView.textContainerOrigin
                accessory.host.frame = CGRect(x: origin.x, y: origin.y + y, width: columnLayout.measure, height: accessory.height)
            }
        }
    }
#endif
