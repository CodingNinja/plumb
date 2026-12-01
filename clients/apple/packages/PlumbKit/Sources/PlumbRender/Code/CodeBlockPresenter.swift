#if os(macOS)
    import AppKit
    import ObjectiveC
    import PlumbDesign

    /// The code blocks of PlumbRender as one installable piece: the builder, the card decoration and the hover
    /// controls share one catalog.
    public struct CodeBlockSupport: Sendable {
        public let catalog: CodeBlockCatalog

        public init(catalog: CodeBlockCatalog = CodeBlockCatalog()) {
            self.catalog = catalog
        }

        public var builder: CodeBlockExtension { CodeBlockExtension(catalog: catalog) }
        public var decoration: CodeBackgroundDecoration { CodeBackgroundDecoration(catalog: catalog) }

        /// Adds the builder and the decoration to an extension set.
        public func install(into extensions: inout RenderExtensions) {
            extensions.install(builder)
            extensions.install(decoration)
            extensions.install(CodeScrollFade(catalog: catalog))
        }

        /// Connects the catalog to a reader (the decoration reads the installed document and overlays through it)
        /// and adds the hover controls.
        /// The presenter lives as long as the reader does.
        @MainActor @discardableResult
        public func attach(to reader: ReaderTextView, copy: @escaping @MainActor (String) -> Void = CodeBlockPresenter.copyToPasteboard) -> CodeBlockPresenter {
            let presenter = CodeBlockPresenter(reader: reader, catalog: catalog, copy: copy)
            objc_setAssociatedObject(reader, &CodeBlockPresenter.associationKey, presenter, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
            return presenter
        }
    }

    /// The hover controls of the code blocks (APP_DESIGN §5.3.2: copy button on hover; §10.3: an overlay view): one
    /// small copy button that follows the pointer to the code block under it, at the card's top right left of the
    /// language label. Copy puts the block's exact source text, from the render tree, on the pasteboard. It also
    /// repaints the cards when overlays change (line numbers).
    @MainActor
    public final class CodeBlockPresenter: NSObject {
        public static let buttonSize: CGFloat = 24
        nonisolated(unsafe) fileprivate static var associationKey = 0

        private weak var reader: ReaderTextView?
        private let catalog: CodeBlockCatalog
        private let copy: @MainActor (String) -> Void
        public let button: NSButton
        /// "Copy formatted", beside the copy button, while a JSON block shows its formatted view.
        public let copyFormattedButton: NSButton
        /// The As written / Formatted switch beside the language label of a JSON block.
        public let formatSwitch: NSSegmentedControl
        /// Where the code block's choices go (the reader's session); nothing happens without it.
        public var onAction: (@MainActor (CodeAction) -> Void)?
        /// The block the button is on, nil while it is hidden.
        public private(set) var hoveredBlockID: String?
        private var resetTask: Task<Void, Never>?

        init(reader: ReaderTextView, catalog: CodeBlockCatalog, copy: @escaping @MainActor (String) -> Void) {
            self.reader = reader
            self.catalog = catalog
            self.copy = copy
            button = NSButton(frame: CGRect(x: 0, y: 0, width: Self.buttonSize, height: Self.buttonSize))
            copyFormattedButton = NSButton(title: String(localized: "code.copyFormatted", table: "Code", bundle: .module), target: nil, action: nil)
            formatSwitch = NSSegmentedControl(
                labels: [String(localized: "code.asWritten", table: "Code", bundle: .module), String(localized: "code.formatted", table: "Code", bundle: .module)],
                trackingMode: .selectOne,
                target: nil,
                action: nil
            )
            super.init()
            catalog.setHost { [weak reader] in
                CodeHostSnapshot(document: reader?.document, overlays: reader?.overlays ?? [])
            }
            button.isBordered = false
            button.bezelStyle = .regularSquare
            button.imagePosition = .imageOnly
            button.contentTintColor = NSColor.ds.labelSecondary
            button.target = self
            button.action = #selector(copyClicked)
            button.isHidden = true
            Self.setSymbol("doc.on.doc", on: button)
            button.setAccessibilityLabel(String(localized: "code.copy", table: "Code", bundle: .module))
            button.toolTip = String(localized: "code.copy", table: "Code", bundle: .module)
            copyFormattedButton.isBordered = false
            copyFormattedButton.font = CodeBackgroundDecoration.labelFont
            copyFormattedButton.contentTintColor = NSColor.ds.labelSecondary
            copyFormattedButton.target = self
            copyFormattedButton.action = #selector(copyFormattedClicked)
            copyFormattedButton.sizeToFit()
            copyFormattedButton.isHidden = true
            formatSwitch.controlSize = .mini
            formatSwitch.font = NSFont.systemFont(ofSize: NSFont.systemFontSize(for: .mini))
            formatSwitch.target = self
            formatSwitch.action = #selector(formatSwitchChanged)
            formatSwitch.setAccessibilityLabel(String(localized: "code.formatSwitch", table: "Code", bundle: .module))
            formatSwitch.sizeToFit()
            formatSwitch.isHidden = true
            reader.nsTextView.addSubview(button)
            reader.nsTextView.addSubview(copyFormattedButton)
            reader.nsTextView.addSubview(formatSwitch)
            reader.sidewaysScrollTarget = { [weak self] event in self?.sidewaysTarget(for: event) }
            reader.contextMenuProvider = { [weak self] event in self?.menuItems(for: event) ?? [] }
            reader.accessibilityActionsProvider = { [weak self] in self?.accessibilityActions() ?? [] }
            reader.copyCodeAtSelection = { [weak self] in self?.copyCodeAtSelection() ?? false }
            reader.nsTextView.addTrackingArea(NSTrackingArea(
                rect: .zero,
                options: [.mouseMoved, .mouseEnteredAndExited, .activeInKeyWindow, .inVisibleRect],
                owner: self
            ))
        }

        deinit {
            catalog.setHost(nil)
        }

        public static func copyToPasteboard(_ text: String) {
            let pasteboard = NSPasteboard.general
            pasteboard.clearContents()
            pasteboard.setString(text, forType: .string)
        }

        private static func setSymbol(_ name: String, on button: NSButton) {
            button.image = NSImage(systemSymbolName: name, accessibilityDescription: nil)
        }

        // MARK: Pointer

        @objc func mouseMoved(with event: NSEvent) {
            guard let reader else { return }
            hover(at: reader.nsTextView.convert(event.locationInWindow, from: nil))
        }

        /// The tracking area asks for entered/exited events; its owner is an NSObject, not an NSResponder, so it must
        /// answer every event the area sends (a missing one throws "unrecognized selector" on each mouse entry).
        @objc func mouseEntered(with _: NSEvent) {}

        @objc func mouseExited(with _: NSEvent) {
            hide()
        }

        /// Moves the copy button to the code block under a point (text view coordinates), or hides it.
        public func hover(at point: CGPoint) {
            guard let reader, let document = reader.document, let block = codeBlock(at: point, reader: reader, document: document),
                  let top = topFrame(of: block, reader: reader)
            else {
                hide()
                return
            }
            if hoveredBlockID != block.id {
                resetTask?.cancel()
                Self.setSymbol("doc.on.doc", on: button)
            }
            let language = catalog.info(for: block.id)?.language ?? ""
            let layout = reader.columnLayout
            let origin = reader.nsTextView.textContainerOrigin
            let reach = CodeGeometry.reach(
                column: CGRect(x: 0, y: 0, width: layout.measure, height: 0),
                wide: CGRect(x: layout.wideMinX - layout.columnMinX, y: 0, width: layout.wideMeasure, height: 0),
                gutterWidth: layout.gutterWidth,
                numbers: false
            )
            let cardMaxX = origin.x + layout.measure + reach.right
            let label = CodeBackgroundDecoration.languageWidth(language)
            var right = cardMaxX - CodeGeometry.languageInset - (label > 0 ? label + 4 : 0)
            let info = catalog.info(for: block.id)
            let y = origin.y + top.minY + 2
            let canFormat = info?.canFormat == true
            formatSwitch.isHidden = !canFormat
            if canFormat {
                formatSwitch.selectedSegment = info?.formatted == true ? 1 : 0
                let size = formatSwitch.frame.size
                formatSwitch.frame = CGRect(x: right - size.width, y: y + (Self.buttonSize - size.height) / 2 - 1, width: size.width, height: size.height)
                right -= size.width + 4
            }
            button.frame = CGRect(x: right - Self.buttonSize + 4, y: y, width: Self.buttonSize, height: Self.buttonSize)
            right -= Self.buttonSize
            let showCopyFormatted = canFormat && info?.formatted == true
            copyFormattedButton.isHidden = !showCopyFormatted
            if showCopyFormatted {
                let size = copyFormattedButton.frame.size
                copyFormattedButton.frame = CGRect(x: right - size.width + 4, y: y + (Self.buttonSize - size.height) / 2, width: size.width, height: size.height)
            }
            hoveredBlockID = block.id
            button.isHidden = false
        }

        private func hide() {
            hoveredBlockID = nil
            button.isHidden = true
            copyFormattedButton.isHidden = true
            formatSwitch.isHidden = true
        }

        // MARK: Sideways scroll

        /// The code block under a scroll event as something that scrolls sideways, when it overflows. Whether the event
        /// is sideways enough, and who owns the gesture, is `ScrollGestureRouter`'s; vertical scrolling is never taken.
        func sidewaysTarget(for event: NSEvent) -> SidewaysScrollTarget? {
            guard let reader, let document = reader.document,
                  let block = codeBlock(at: reader.nsTextView.convert(event.locationInWindow, from: nil), reader: reader, document: document),
                  let info = catalog.info(for: block.id), let width = info.contentWidth
            else { return nil }
            let layout = reader.columnLayout
            let reach = CodeGeometry.reach(
                column: CGRect(x: 0, y: 0, width: layout.measure, height: 0),
                wide: CGRect(x: layout.wideMinX - layout.columnMinX, y: 0, width: layout.wideMeasure, height: 0),
                gutterWidth: layout.gutterWidth,
                numbers: false
            )
            let inner = layout.measure + reach.right - DS.Metric.codeBlockPaddingH
            let maxOffset = max(0, width - inner)
            let id = block.id
            return SidewaysScrollTarget(overflows: maxOffset > 0) { [weak self] event in
                // Shift turns a mouse wheel's vertical clicks sideways.
                let delta = event.modifierFlags.contains(.shift) && event.scrollingDeltaX == 0 ? event.scrollingDeltaY : event.scrollingDeltaX
                self?.moveScroll(of: id, by: -delta, max: maxOffset)
            }
        }

        /// Sets a block's sideways scroll (clamped) and redraws; false when it did not move.
        @discardableResult
        func moveScroll(of blockID: String, by delta: CGFloat, max maxOffset: CGFloat) -> Bool {
            let current = catalog.scroll(for: blockID)
            let next = min(max(0, current + delta), maxOffset)
            guard next != current else { return true }
            catalog.setScroll(next, for: blockID)
            reader?.nsTextView.needsDisplay = true
            return true
        }

        // MARK: Format and wrap

        @objc private func formatSwitchChanged() {
            guard let id = hoveredBlockID else { return }
            let formatted = formatSwitch.selectedSegment == 1
            hide()
            onAction?(.setFormatted(blockID: id, formatted: formatted))
        }

        @objc public func copyFormattedClicked() {
            guard let id = hoveredBlockID, let text = catalog.info(for: id)?.formattedSource else { return }
            copy(text)
        }

        /// The code block menu items for a right click: Copy Code, Show Formatted / As Written, Copy Formatted and
        /// Wrap Lines. Empty when the click is not on a code block.
        func menuItems(for event: NSEvent) -> [NSMenuItem] {
            guard let reader, let document = reader.document,
                  let block = codeBlock(at: reader.nsTextView.convert(event.locationInWindow, from: nil), reader: reader, document: document)
            else { return [] }
            return menuItems(forBlockID: block.id)
        }

        func menuItems(forBlockID blockID: String) -> [NSMenuItem] {
            guard let reader, let info = catalog.info(for: blockID) else { return [] }
            func item(_ key: String.LocalizationValue, _ action: Selector) -> NSMenuItem {
                let item = NSMenuItem(title: String(localized: key, table: "Code", bundle: .module), action: action, keyEquivalent: "")
                item.target = self
                item.representedObject = blockID
                return item
            }
            var items = [item("code.copyAsWritten", #selector(menuCopyCode(_:)))]
            if info.canFormat {
                items.append(item(info.formatted ? "code.showAsWritten" : "code.showFormatted", #selector(menuToggleFormatted(_:))))
                if info.formatted { items.append(item("code.copyFormatted", #selector(menuCopyFormatted(_:)))) }
            }
            let wrap = item("code.wrapLines", #selector(menuToggleWrap(_:)))
            wrap.state = reader.context.wrapCode ? .on : .off
            items.append(wrap)
            return items
        }

        @objc private func menuCopyCode(_ sender: NSMenuItem) {
            if let id = sender.representedObject as? String { copyBlock(id) }
        }

        // MARK: Keyboard and VoiceOver (audit ENG-12)

        /// Copies a block's source and says so to VoiceOver.
        @discardableResult
        func copyBlock(_ id: String) -> Bool {
            guard let info = catalog.info(for: id) else { return false }
            copy(info.source)
            announceCopied()
            return true
        }

        private func announceCopied() {
            guard let view = reader?.nsTextView else { return }
            NSAccessibility.post(element: view, notification: .announcementRequested, userInfo: [
                .announcement: String(localized: "code.copied", table: "Code", bundle: .module),
                .priority: NSAccessibilityPriorityLevel.high.rawValue,
            ])
        }

        /// The code block holding the selection or insertion point.
        func codeBlockAtSelection() -> RenderDocument.Block? {
            guard let reader, let document = reader.document else { return nil }
            let location = reader.nsTextView.selectedRange().location
            guard let block = reader.block(containing: location, in: document), block.kind == .code else { return nil }
            return block
        }

        func copyCodeAtSelection() -> Bool {
            guard let block = codeBlockAtSelection() else { return false }
            return copyBlock(block.id)
        }

        /// One "Copy … code" action per code block on screen (or the one holding the selection), so VoiceOver users
        /// reach the copy button that sighted users get on hover.
        func accessibilityActions() -> [NSAccessibilityCustomAction] {
            guard let reader, let document = reader.document else { return [] }
            var ids: [String] = []
            if let block = codeBlockAtSelection() { ids.append(block.id) }
            let visible = reader.nsTextView.visibleRect
            let origin = reader.nsTextView.textContainerOrigin
            for block in document.blocks where block.kind == .code && !ids.contains(block.id) && ids.count < 8 {
                guard let range = reader.textRange(block.renderedRange),
                      let frame = reader.textLayoutManager.textLayoutFragment(for: range.location)?.layoutFragmentFrame
                else { continue }
                if frame.offsetBy(dx: origin.x, dy: origin.y).intersects(visible) { ids.append(block.id) }
            }
            return ids.compactMap { id in
                guard let info = catalog.info(for: id) else { return nil }
                let first = info.source.split(separator: "\n", omittingEmptySubsequences: true).first.map { String($0.trimmingCharacters(in: .whitespaces).prefix(30)) } ?? ""
                let name = info.language.isEmpty
                    ? String(localized: "code.copyActionPlain \(first)", table: "Code", bundle: .module)
                    : String(localized: "code.copyAction \(info.language) \(first)", table: "Code", bundle: .module)
                return NSAccessibilityCustomAction(name: name) { [weak self] in self?.copyBlock(id) ?? false }
            }
        }

        @objc private func menuCopyFormatted(_ sender: NSMenuItem) {
            if let id = sender.representedObject as? String, let text = catalog.info(for: id)?.formattedSource { copy(text) }
        }

        @objc private func menuToggleFormatted(_ sender: NSMenuItem) {
            guard let id = sender.representedObject as? String, let info = catalog.info(for: id) else { return }
            hide()
            onAction?(.setFormatted(blockID: id, formatted: !info.formatted))
        }

        @objc private func menuToggleWrap(_: NSMenuItem) {
            guard let reader else { return }
            onAction?(.setWrap(!reader.context.wrapCode))
        }

        private func codeBlock(at point: CGPoint, reader: ReaderTextView, document: RenderDocument) -> RenderDocument.Block? {
            let origin = reader.nsTextView.textContainerOrigin
            let local = CGPoint(x: point.x - origin.x, y: point.y - origin.y)
            let manager = reader.textLayoutManager
            guard let fragment = manager.textLayoutFragment(for: local) else { return nil }
            let content = reader.textContentStorage
            let offset = content.offset(from: content.documentRange.location, to: fragment.rangeInElement.location)
            // The card reaches past the column, and a fragment is found by its row, so any point on a code row counts.
            guard let block = reader.block(containing: offset, in: document), block.kind == .code else { return nil }
            return block
        }

        /// The frame of the block's first line fragment, in container coordinates.
        private func topFrame(of block: RenderDocument.Block, reader: ReaderTextView) -> CGRect? {
            guard let range = reader.textRange(block.renderedRange) else { return nil }
            // Only the first line: laying out the whole block on every mouse move made the first hover over a
            // 10,000-line block stall the reader (audit ENG-03).
            let manager = reader.textLayoutManager
            let first = manager.location(range.location, offsetBy: 1).flatMap { NSTextRange(location: range.location, end: $0) } ?? range
            manager.ensureLayout(for: first)
            return manager.textLayoutFragment(for: range.location)?.layoutFragmentFrame
        }

        // MARK: Copy

        /// Puts the hovered block's source text on the pasteboard and shows a checkmark for a moment.
        @objc public func copyClicked() {
            guard let id = hoveredBlockID, copyBlock(id) else { return }
            Self.setSymbol("checkmark", on: button)
            resetTask?.cancel()
            resetTask = Task { @MainActor [weak self] in
                try? await Task.sleep(for: .seconds(1.5))
                guard !Task.isCancelled, let self else { return }
                Self.setSymbol("doc.on.doc", on: button)
            }
        }

        // MARK: Line numbers

        /// Redraws the code cards after `ReaderTextView.setOverlays`: line numbers depend on every overlay of a block,
        /// while the reader repaints only the lines an overlay covers.
        public func overlaysChanged() {
            guard let reader else { return }
            reader.nsTextView.needsDisplay = true
        }
    }
#endif
