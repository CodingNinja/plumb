#if os(macOS)
    import AppKit

    /// Supplies the reader's custom VoiceOver rotors (Headings, Claims, Findings: m6b-25). ReaderTextView's text
    /// view consults it from its `accessibilityCustomRotors()` override, after the rotors AppKit provides.
    @MainActor
    public protocol ReaderAccessibilityRotorProviding {
        func customRotors(for reader: ReaderTextView) -> [NSAccessibilityCustomRotor]
    }

    /// The TextKit 2 NSTextView inside ReaderTextView: read-only, selectable and findable. Never touch its
    /// `layoutManager`: asking for it silently switches the view to TextKit 1.
    final class ReaderNSTextView: NSTextView {
        weak var reader: ReaderTextView?
        private let hosts = NSHashTable<ReaderAttachmentHostView>.weakObjects()

        var surface: ReaderSurface? { (textContainer as? ReaderTextContainer)?.surface }

        func register(_ host: ReaderAttachmentHostView) {
            hosts.add(host)
        }

        /// Block attachments overhang their slot to the wide measure; clicks there go to the attachment's view.
        override func hitTest(_ point: NSPoint) -> NSView? {
            let hit = super.hitTest(point)
            guard hit == nil || hit === self else {
                return hit
            }
            for host in hosts.allObjects where host.placement == .block && host.window === window {
                let local = host.convert(point, from: superview)
                if host.content.frame.contains(local) {
                    return host.content.hitTest(local) ?? host.content
                }
            }
            return hit
        }

        /// The system menu (Copy, Look Up, Services) plus what the reader's blocks add under the pointer (a code block's
        /// Wrap Lines, Show Formatted, Copy Formatted).
        override func menu(for event: NSEvent) -> NSMenu? {
            let menu = super.menu(for: event)
            let links = reader?.linkMenuItems(for: event) ?? []
            let extra = reader?.contextMenuProvider?(event) ?? []
            guard !extra.isEmpty || !links.isEmpty else { return menu }
            let result = menu ?? NSMenu()
            // Open Link and Copy Link come first, as in Safari and Mail.
            if !links.isEmpty {
                for (index, item) in links.enumerated() { result.insertItem(item, at: index) }
                if result.numberOfItems > links.count { result.insertItem(.separator(), at: links.count) }
            }
            if !extra.isEmpty {
                if result.numberOfItems > 0 { result.addItem(.separator()) }
                for item in extra { result.addItem(item) }
            }
            return result
        }

        /// A plain click on a link follows it; dragging across it still selects. The text view tracks the whole press inside
        /// `super`, so the link is found at the press and followed only when the button comes up on the same link with
        /// nothing selected. Shift extends a selection and Control opens the menu, so neither follows.
        override func mouseDown(with event: NSEvent) {
            let modifiers = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
            let press = convert(event.locationInWindow, from: nil)
            let hit = event.clickCount == 1 && modifiers.isDisjoint(with: [.shift, .control]) ? reader?.linkHit(atViewPoint: press) : nil
            reader?.setFocusedLink(nil)
            super.mouseDown(with: event)
            guard let hit, selectedRange().length == 0, let release = window?.currentEvent, release.type == .leftMouseUp else { return }
            let point = convert(release.locationInWindow, from: nil)
            guard reader?.linkHit(atViewPoint: point) == hit else { return }
            reader?.activateLink(atViewPoint: point, modifiers: modifiers)
        }

        /// Pointing hand over the links that open, and their tooltips (the destination, or why a broken one does not open).
        override func resetCursorRects() {
            super.resetCursorRects()
            reader?.resetLinkAffordances()
        }

        @objc func view(_: NSView, stringForToolTip _: NSView.ToolTipTag, point _: NSPoint, userData data: UnsafeMutableRawPointer?) -> String {
            guard let tips = reader?.linkTips, let data else { return "" }
            let index = Int(bitPattern: data) - 1
            return tips.indices.contains(index) ? tips[index] : ""
        }

        /// Copy writes what the reader shows, as text: the invisible wrap markers of code blocks
        /// (CodeWrap.breakCharacter) come out, and a table, diagram or formula in the selection is written as its text
        /// (tab-separated rows, which paste as a table into Numbers; the Mermaid source; the TeX) instead of the object
        /// replacement character that stands for it in the text (audit ENG-07).
        override func writeSelection(to pboard: NSPasteboard, types: [NSPasteboard.PasteboardType]) -> Bool {
            guard let storage = textStorage else { return super.writeSelection(to: pboard, types: types) }
            let ranges = selectedRanges.map(\.rangeValue).filter { $0.length > 0 && NSMaxRange($0) <= storage.length }
            let selected = ranges.map { storage.attributedSubstring(from: $0) }
            let marker = String(CodeWrap.breakCharacter)
            let hasObjects = selected.contains { Self.containsReaderAttachment($0) }
            let hasMarkers = selected.contains { $0.string.contains(marker) }
            guard hasObjects || hasMarkers, types.contains(.string) else { return super.writeSelection(to: pboard, types: types) }
            // The styled flavours would carry the markers or an empty attachment; the plain text is what is meant.
            let text = selected.map { Self.copyText(of: $0) }.joined(separator: "\n")
            pboard.declareTypes([.string], owner: nil)
            return pboard.setString(text, forType: .string)
        }

        static func containsReaderAttachment(_ text: NSAttributedString) -> Bool {
            var found = false
            text.enumerateAttribute(.attachment, in: NSRange(location: 0, length: text.length)) { value, _, stop in
                if value is ReaderTextAttachment { found = true; stop.pointee = true }
            }
            return found
        }

        /// A selected run as text: attachments as their text form, wrap markers removed.
        static func copyText(of text: NSAttributedString) -> String {
            let out = NSMutableString(string: text.string)
            var replacements: [(NSRange, String)] = []
            text.enumerateAttribute(.attachment, in: NSRange(location: 0, length: text.length)) { value, range, _ in
                guard let attachment = value as? ReaderTextAttachment else { return }
                replacements.append((range, copyText(of: attachment)))
            }
            for (range, replacement) in replacements.reversed() {
                out.replaceCharacters(in: range, with: replacement)
            }
            return (out as String).replacingOccurrences(of: String(CodeWrap.breakCharacter), with: "")
        }

        /// What an attachment copies as. Kinds with no text form copy as nothing rather than U+FFFC.
        static func copyText(of attachment: ReaderTextAttachment) -> String {
            let descriptor = attachment.descriptor
            switch descriptor.kind {
            case .table:
                let model = (attachment.provider as? TableAttachmentProvider)?.model(for: descriptor) ?? descriptor.tableModel
                return model?.tsv ?? ""
            case .mermaid:
                return descriptor.mermaidSource?.source ?? ""
            case .math:
                guard let math = descriptor.mathSource else { return "" }
                return math.isInline ? "$\(math.tex)$" : "$$\n\(math.tex)\n$$"
            default:
                return ""
            }
        }

        private let sidewaysScroll = SidewaysScrollCoordinator()

        override func scrollWheel(with event: NSEvent) {
            routeScroll(event, candidate: reader?.sidewaysScrollTarget?(event))
        }

        /// Every scroll event of the reader, including the ones tables forward, goes through one rule: the page moves
        /// unless a clearly sideways gesture starts on a block that overflows (SidewaysScroll.swift).
        func routeScroll(_ event: NSEvent, candidate: SidewaysScrollTarget?) {
            sidewaysScroll.handle(event, candidate: candidate) { super.scrollWheel(with: $0) }
        }

        /// Tab and Shift-Tab step through the links (Safari's "Press Tab to highlight each item"); Return follows the one
        /// the keyboard is on (Command: new tab, Option: new window); Escape lets go of it. Past the last link Tab moves on
        /// to the next control, as everywhere else. Otherwise Return goes to the reader's `onReturnKey` first.
        override func keyDown(with event: NSEvent) {
            let modifiers = event.modifierFlags.intersection(.deviceIndependentFlagsMask).subtracting([.numericPad, .function])
            let isReturn = [36, 76].contains(event.keyCode)
            if event.keyCode == 48, modifiers.isSubset(of: [.shift]), let reader {
                let forward = !modifiers.contains(.shift)
                if reader.moveLinkFocus(forward: forward) { return }
                if forward { window?.selectNextKeyView(self) } else { window?.selectPreviousKeyView(self) }
                return
            }
            if isReturn, modifiers.isSubset(of: [.command, .option]), reader?.activateFocusedLink(modifiers: modifiers) == true {
                return
            }
            if event.keyCode == 53, modifiers.isEmpty, reader?.focusedLink != nil {
                reader?.setFocusedLink(nil)
                return
            }
            if event.keyCode == 53, modifiers.isEmpty, reader?.isFindBarVisible == true {
                reader?.hideFindBar()
                return
            }
            if isReturn, modifiers.isEmpty, let handler = reader?.onReturnKey, handler() {
                return
            }
            super.keyDown(with: event)
        }

        override func resignFirstResponder() -> Bool {
            reader?.setFocusedLink(nil)
            reader?.updateHoveredLink(atViewPoint: nil)
            return super.resignFirstResponder()
        }

        // MARK: Hover

        private var linkTrackingArea: NSTrackingArea?

        override func updateTrackingAreas() {
            super.updateTrackingAreas()
            if let linkTrackingArea { removeTrackingArea(linkTrackingArea) }
            let area = NSTrackingArea(rect: .zero, options: [.cursorUpdate, .mouseMoved, .mouseEnteredAndExited, .activeInKeyWindow, .inVisibleRect], owner: self, userInfo: nil)
            addTrackingArea(area)
            linkTrackingArea = area
        }

        override func mouseMoved(with event: NSEvent) {
            super.mouseMoved(with: event)
            let point = convert(event.locationInWindow, from: nil)
            reader?.updateHoveredLink(atViewPoint: point)
            // NSTextView sets its I-beam from cursor rects and does not look at links: the cursor is set here, on every move.
            reader?.cursor(atViewPoint: point).set()
        }

        /// The system asks for the cursor when the pointer enters the text or the window becomes key: a link gets the pointing
        /// hand, the rest is the text view's own.
        override func cursorUpdate(with event: NSEvent) {
            let point = convert(event.locationInWindow, from: nil)
            if let reader, reader.cursor(atViewPoint: point) == NSCursor.pointingHand {
                NSCursor.pointingHand.set()
                return
            }
            super.cursorUpdate(with: event)
        }

        override func mouseExited(with event: NSEvent) {
            super.mouseExited(with: event)
            reader?.updateHoveredLink(atViewPoint: nil)
        }

        /// The hover tint and keyboard focus ring go over the text.
        override func draw(_ dirtyRect: NSRect) {
            super.draw(dirtyRect)
            reader?.drawLinkHighlights(in: dirtyRect)
            reader?.drawFindHighlights(in: dirtyRect)
        }

        // MARK: Find (the reader's own NSTextFinder, b2-34)

        /// Find…, Find Next, Find Previous and Use Selection for Find, from the menu or ⌘F ⌘G ⇧⌘G ⌘E, in either of AppKit's
        /// two spellings of the same action.
        @objc override func performTextFinderAction(_ sender: Any?) {
            guard let tag = (sender as? NSMenuItem)?.tag ?? (sender as? NSControl)?.tag, let action = NSTextFinder.Action(rawValue: tag) else { return }
            reader?.performFindAction(action)
            if action == .nextMatch || action == .previousMatch || action == .setSearchString { reader?.announceMatches(stepping: true) }
        }

        @objc override func performFindPanelAction(_ sender: Any?) {
            performTextFinderAction(sender)
        }

        override func validateUserInterfaceItem(_ item: any NSValidatedUserInterfaceItem) -> Bool {
            if item.action == #selector(performTextFinderAction(_:)) || item.action == #selector(performFindPanelAction(_:)),
               let action = NSTextFinder.Action(rawValue: item.tag) {
                return reader?.validateFindAction(action) ?? false
            }
            return super.validateUserInterfaceItem(item)
        }

        /// The text's own children, then the accessories (evidence cards) under their blocks.
        override func accessibilityChildren() -> [Any]? {
            let children = super.accessibilityChildren() ?? []
            guard let accessories = reader?.accessoryViews, !accessories.isEmpty else {
                return children
            }
            return children + accessories
        }

        override func accessibilityCustomActions() -> [NSAccessibilityCustomAction]? {
            let own = super.accessibilityCustomActions() ?? []
            let blocks = reader?.accessibilityActionsProvider?() ?? []
            return own + blocks
        }

        /// Copies the code block the selection or insertion point is in (an Edit menu item can send it).
        @objc func copyCode(_: Any?) {
            reader?.copyCodeAtSelection?()
        }

        override func accessibilityCustomRotors() -> [NSAccessibilityCustomRotor] {
            let rotors = super.accessibilityCustomRotors()
            guard let reader, let provider = reader.accessibilityRotorProvider else {
                return rotors
            }
            return rotors + provider.customRotors(for: reader)
        }
    }
#endif
