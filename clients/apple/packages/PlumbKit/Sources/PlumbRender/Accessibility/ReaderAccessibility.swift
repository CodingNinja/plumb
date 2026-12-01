#if os(macOS)
    import AppKit
    import PlumbClient
    import PlumbDesign

    /// The reader's accessibility, wired to one text view and its gutter (APP_DESIGN §5.11, §5.7.6):
    /// - the Headings, Claims and Findings rotors (through `ReaderTextView.accessibilityRotorProvider`), every result
    ///   targeting an installed text range;
    /// - one accessibility element per gutter marker and per living reference, under a group that is a subview of the reader (NSTextView lists no subviews among its accessibility children, so the group sits beside the scroll view: after the
    ///   text in the focus order, and in the reader's `accessibilityChildren`);
    /// - ⌘L / ⇧⌘L (`nextPin`, `previousPin`) that move VoiceOver focus onto the marker as well.
    @MainActor
    public final class ReaderAccessibility: ReaderAccessibilityRotorProviding {
        public private(set) weak var reader: ReaderTextView?
        public private(set) weak var gutter: ReaderGutter?
        /// The container of the marker elements; a subview of the reader after its scroll view, so the text comes first.
        public let container: ReaderMarkerContainerView
        /// Overrides the system setting (tests).
        public var differentiateWithoutColorOverride: Bool?
        private var rotorDelegates: [ReaderRotorKind: RotorDelegate] = [:]
        private var elements: [String: ReaderMarkerElement] = [:]

        /// The order Tab moves through the reader's regions: banner actions, header, text, pins.
        public static let focusOrder: [ReaderFocusRegion] = ReaderFocusRegion.allCases

        public init(reader: ReaderTextView, gutter: ReaderGutter) {
            self.reader = reader
            self.gutter = gutter
            container = ReaderMarkerContainerView(frame: reader.bounds)
            container.owner = self
            reader.addSubview(container)
            reader.accessibilityRotorProvider = self
        }

        var differentiateWithoutColor: Bool {
            differentiateWithoutColorOverride ?? reader?.dsAppearance.differentiateWithoutColor ?? false
        }

        // MARK: Rotors

        /// The overlays the rotors and elements describe: the ones the gutter shows (AI filter applied).
        var overlays: [RenderOverlay] {
            guard let gutter else { return reader?.overlays ?? [] }
            return gutter.shown
        }

        var aiEnabled: Bool { gutter?.aiEnabled ?? true }

        public func entries(_ kind: ReaderRotorKind) -> [ReaderRotorEntry] {
            guard let document = reader?.document else { return [] }
            return ReaderAccessibilityModel.entries(kind, document: document, overlays: overlays, aiEnabled: aiEnabled)
        }

        public func customRotors(for reader: ReaderTextView) -> [NSAccessibilityCustomRotor] {
            ReaderRotorKind.allCases.map { kind in
                let delegate = rotorDelegates[kind] ?? RotorDelegate(owner: self, kind: kind)
                rotorDelegates[kind] = delegate
                return NSAccessibilityCustomRotor(label: kind.title, itemSearchDelegate: delegate)
            }
        }

        fileprivate func result(_ entry: ReaderRotorEntry) -> NSAccessibilityCustomRotor.ItemResult? {
            guard let reader else { return nil }
            let length = reader.nsTextView.textStorage?.length ?? 0
            guard entry.renderedRange.upperBound <= length else { return nil }
            let result = NSAccessibilityCustomRotor.ItemResult(targetElement: reader.nsTextView)
            result.targetRange = NSRange(location: entry.renderedRange.lowerBound, length: entry.renderedRange.count)
            result.customLabel = entry.label
            return result
        }

        /// The entry after (or before) a position, as a rotor's search asks: `from` nil starts at the top (or the
        /// bottom going backwards). A filter keeps entries whose label contains it.
        static func step(_ entries: [ReaderRotorEntry], from location: Int?, forward: Bool, filter: String?) -> ReaderRotorEntry? {
            let kept = entries.filter { entry in
                guard let filter, !filter.isEmpty else { return true }
                return entry.label.localizedCaseInsensitiveContains(filter)
            }
            guard let location else { return forward ? kept.first : kept.last }
            return forward ? kept.first { $0.renderedRange.lowerBound > location } : kept.last { $0.renderedRange.lowerBound < location }
        }

        // MARK: Marker elements

        /// The marker and reference elements, markers first (in source order), then references; stable objects per
        /// overlay id so VoiceOver focus survives a refresh.
        public func markerElements() -> [ReaderMarkerElement] {
            guard let reader, let document = reader.document else { return [] }
            let placed = ReaderAccessibilityModel.placed(overlays, in: document).compactMap { item in
                GutterMarkerKind(item.overlay).map { (item.overlay, $0, item.range) }
            }
            var result: [ReaderMarkerElement] = []
            var seen = Set<String>()
            for (index, (overlay, marker, range)) in placed.enumerated() {
                let element = elements[overlay.id] ?? ReaderMarkerElement(owner: self)
                elements[overlay.id] = element
                seen.insert(overlay.id)
                element.overlay = overlay
                element.renderedRange = range
                var label = ReaderAccessibilityModel.markerLabel(marker, overlay: overlay, position: index + 1, of: placed.count)
                element.setAccessibilityTitle(differentiateWithoutColor ? ReaderAccessibilityModel.shortLabel(marker) : nil)
                if differentiateWithoutColor {
                    label = ReaderAccessibilityModel.shortLabel(marker) + ". " + label
                }
                element.setAccessibilityLabel(label)
                element.setAccessibilityParent(container)
                element.setAccessibilityFrameInParentSpace(frame(of: range))
                result.append(element)
            }
            for (index, reference) in ReaderAccessibilityModel.references(in: document).enumerated() {
                let key = "reference.\(index)"
                let element = elements[key] ?? ReaderMarkerElement(owner: self)
                elements[key] = element
                seen.insert(key)
                element.overlay = nil
                element.renderedRange = reference.range
                let action = ReaderLinkAction.resolve(reference.target, currentDocUID: document.id.docUID)
                element.link = action == .none ? nil : ReaderLinkClick(link: reference.target, action: action)
                element.setAccessibilityTitle(nil)
                let probable = ReaderLinkProbable.suggestion(for: reference.target)
                element.setAccessibilityLabel(probable.map(ReaderLinkProbable.accessibilityLabel) ?? ReaderAccessibilityModel.referenceLabel(reference.target))
                element.setAccessibilityCustomActions(probable.map { suggestion in probableActions(for: element, suggestion: suggestion) })
                element.setAccessibilityParent(container)
                element.setAccessibilityFrameInParentSpace(frame(of: reference.range))
                result.append(element)
            }
            elements = elements.filter { seen.contains($0.key) }
            return result
        }

        /// The element of one overlay, after a refresh.
        public func element(forOverlay id: String) -> ReaderMarkerElement? {
            _ = markerElements()
            return elements[id]
        }

        /// A range's first line, across the gutter and the text, in the container's coordinates.
        func frame(of range: Range<Int>) -> NSRect {
            guard let reader, let location = reader.textRange(range)?.location,
                  let fragment = reader.textLayoutManager.textLayoutFragment(for: location)
            else {
                return .zero
            }
            let content = reader.textContentStorage
            let start = content.offset(from: content.documentRange.location, to: location)
            let fragmentStart = content.offset(from: content.documentRange.location, to: fragment.rangeInElement.location)
            let inFragment = start - fragmentStart
            let line = fragment.textLineFragments.first { NSLocationInRange(inFragment, $0.characterRange) } ?? fragment.textLineFragments.first
            let bounds = line?.typographicBounds ?? CGRect(origin: .zero, size: fragment.layoutFragmentFrame.size)
            let origin = reader.nsTextView.textContainerOrigin
            let gutterWidth = reader.columnLayout.gutterWidth
            let shift = (fragment as? ReaderLayoutFragment)?.gutterShift(layout: reader.columnLayout) ?? 0
            let inTextView = NSRect(
                x: origin.x - gutterWidth - shift,
                y: origin.y + fragment.layoutFragmentFrame.minY + bounds.minY,
                width: gutterWidth,
                height: bounds.height
            )
            return container.convert(inTextView, from: reader.nsTextView)
        }

        // MARK: Keyboard

        /// ⌘L: the gutter moves to the next pin, and VoiceOver focus follows.
        @discardableResult
        public func nextPin() -> RenderOverlay? {
            move(gutter?.nextPin())
        }

        /// ⇧⌘L: the previous pin.
        @discardableResult
        public func previousPin() -> RenderOverlay? {
            move(gutter?.previousPin())
        }

        private func move(_ overlay: RenderOverlay?) -> RenderOverlay? {
            if let overlay, let element = element(forOverlay: overlay.id) {
                NSAccessibility.post(element: element, notification: .focusedUIElementChanged)
            }
            return overlay
        }

        /// "Open <path>" and "Show choices" for a link to a missing file with a likely match.
        private func probableActions(for element: ReaderMarkerElement, suggestion: LinkSuggestion) -> [NSAccessibilityCustomAction] {
            func action(_ name: String, _ request: ReaderProbableRequest) -> NSAccessibilityCustomAction {
                NSAccessibilityCustomAction(name: name) { [weak self, weak element] in
                    // AppKit performs custom actions on the main thread.
                    nonisolated(unsafe) let owner = self
                    nonisolated(unsafe) let element = element
                    return MainActor.assumeIsolated {
                        guard let owner, let element, var click = element.link else { return false }
                        click.range = element.renderedRange
                        guard let reader = owner.reader, let hook = reader.onProbableLink else { return false }
                        hook(click, request)
                        return true
                    }
                }
            }
            return [
                action(String(format: ReaderLinkText.string("probable.action.open"), suggestion.path), .openProbable),
                action(ReaderLinkText.string("probable.action.choices"), .showChoices),
            ]
        }

        fileprivate func activate(_ element: ReaderMarkerElement) -> Bool {
            if let link = element.link, element.overlay == nil {
                return reader?.activate(link, over: element.renderedRange) ?? false
            }
            guard let gutter, let overlay = element.overlay, let block = gutter.blockRange(of: overlay) else { return false }
            gutter.onPinActivated?(overlay, block)
            return true
        }
    }

    /// An accessibility element for one gutter marker or living reference.
    public final class ReaderMarkerElement: NSAccessibilityElement {
        weak var owner: ReaderAccessibility?
        /// Nil for a living reference.
        public internal(set) var overlay: RenderOverlay?
        public internal(set) var renderedRange: Range<Int> = 0 ..< 0
        /// A living reference that opens or explains itself: VoiceOver sees a link, and pressing it follows it.
        var link: ReaderLinkClick?

        @MainActor
        init(owner: ReaderAccessibility) {
            self.owner = owner
            super.init()
        }

        override public func accessibilityRole() -> NSAccessibility.Role? {
            if overlay != nil { return .button }
            return link == nil ? .staticText : .link
        }

        override public func isAccessibilityElement() -> Bool { true }

        override public func accessibilityPerformPress() -> Bool {
            // AppKit asks on the main thread.
            nonisolated(unsafe) let element = self
            return MainActor.assumeIsolated { element.owner?.activate(element) ?? false }
        }
    }

    /// The group of marker elements. It is a subview of the reader, drawn never and hit by nothing.
    @MainActor
    public final class ReaderMarkerContainerView: NSView {
        weak var owner: ReaderAccessibility?

        override public var isFlipped: Bool { true }

        override public init(frame: NSRect) {
            super.init(frame: frame)
            autoresizingMask = [.width, .height]
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) {
            fatalError("ReaderMarkerContainerView is built in code")
        }

        override public func hitTest(_: NSPoint) -> NSView? { nil }

        override public func isAccessibilityElement() -> Bool { true }

        override public func accessibilityRole() -> NSAccessibility.Role? { .group }

        override public func accessibilityLabel() -> String? { ReaderAccessibilityText.string("markers.container") }

        override public func accessibilityChildren() -> [Any]? { owner?.markerElements() ?? [] }
    }

    private final class RotorDelegate: NSObject, NSAccessibilityCustomRotorItemSearchDelegate {
        weak var owner: ReaderAccessibility?
        let kind: ReaderRotorKind

        @MainActor
        init(owner: ReaderAccessibility, kind: ReaderRotorKind) {
            self.owner = owner
            self.kind = kind
        }

        nonisolated func rotor(_: NSAccessibilityCustomRotor, resultFor parameters: NSAccessibilityCustomRotor.SearchParameters) -> NSAccessibilityCustomRotor.ItemResult? {
            // AppKit asks on the main thread; ItemResult is not Sendable, so it leaves the closure through a variable.
            nonisolated(unsafe) var found: NSAccessibilityCustomRotor.ItemResult?
            nonisolated(unsafe) let parameters = parameters
            nonisolated(unsafe) let delegate = self
            MainActor.assumeIsolated {
                guard let owner = delegate.owner else { return }
                let kind = delegate.kind
                let current = parameters.currentItem?.targetRange
                let location = current.flatMap { $0.location == NSNotFound ? nil : $0.location }
                let forward = parameters.searchDirection == .next
                if let entry = ReaderAccessibility.step(owner.entries(kind), from: location, forward: forward, filter: parameters.filterString) {
                    found = owner.result(entry)
                }
            }
            return found
        }
    }
#endif
