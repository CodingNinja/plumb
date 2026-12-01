#if os(macOS)
    import AppKit
    import CoreGraphics
    import Foundation
    import PlumbDesign
    import UniformTypeIdentifiers

    /// What the well shows.
    public enum MermaidWellState: Sendable, Equatable {
        /// Not rendered yet: an empty well at the placeholder height.
        case rendering
        /// The vector PDF and its page size in points.
        case rendered(pdf: Data, size: CGSize)
        /// The honest failure: the source as written, the raw detail (shown only in the tooltip and "Copy Details"),
        /// and whether drawing again could help (a renderer fault, not a mistake in the diagram).
        case failed(source: String, message: String, canRetry: Bool)
    }

    /// The Mermaid well (APP_DESIGN §5.3.2): `bg.sunken`, radius 12, padding 16. A rendered diagram is the PDF drawn
    /// through `NSImage` (vector, so sharp at any scale and on any screen), centred and scaled down to fit. A failed
    /// one shows its source in SF Mono and a plain sentence saying why there is no picture (the raw message is the
    /// tooltip), with Try Again for a fault that might pass. Clicking a rendered diagram,
    /// or its button, asks the host to open it larger.
    @MainActor
    public final class MermaidWellView: NSView {
        /// §5.3.2: the well's corner radius (not one of the DS.Radius steps).
        static let radius: CGFloat = 12
        static let padding = DS.Space.l

        public var state: MermaidWellState {
            didSet {
                guard state != oldValue else { return }
                image = Self.image(for: state)
                updateZoomButton()
                updateStateViews()
                needsDisplay = true
                invalidateIntrinsicContentSize()
            }
        }

        /// Asked when the reader clicks the diagram or the zoom button.
        public var onZoom: (@MainActor () -> Void)?
        /// Asked when the reader chooses Try Again on a failed diagram.
        public var onRetry: (@MainActor () -> Void)?
        /// Tests set this to draw the Increase Contrast border without changing the Mac's setting; nil in the app.
        var contrastOverride: Bool?
        /// The Mermaid source, for Copy Diagram Source.
        public var diagramSource = ""
        /// What VoiceOver says for a drawn diagram: its kind and the words in it (ENG-10).
        public var diagramLabel = String(localized: "diagram.label", table: "Diagrams", bundle: .module) {
            didSet { setAccessibilityLabel(Self.accessibilityLabel(for: state, drawn: diagramLabel)) }
        }

        /// How long a diagram may take before the spinner appears: quick draws show nothing extra.
        static let progressDelay: Duration = .milliseconds(150)
        /// Asked when the effective appearance changes (light to dark), so the owner can fetch the other theme.
        public var onAppearanceChange: (@MainActor () -> Void)?

        private let context: RenderContext
        private let sheet: RenderStyleSheet
        private var image: NSImage?
        private let zoomButton = NSButton()
        private let spinner = NSProgressIndicator()
        private let progressLabel = NSTextField(labelWithString: "")
        private let retryButton = NSButton()
        private var progressTask: Task<Void, Never>?

        public init(state: MermaidWellState, context: RenderContext, width: CGFloat) {
            self.state = state
            self.context = context
            sheet = RenderStyleSheet(context: context)
            super.init(frame: CGRect(x: 0, y: 0, width: width, height: 0))
            image = Self.image(for: state)
            frame.size = Self.size(for: state, width: width, context: context)
            configureZoomButton()
            configureStateViews()
            updateZoomButton()
            updateStateViews()
            setAccessibilityElement(true)
            setAccessibilityRole(.image)
            setAccessibilityLabel(Self.accessibilityLabel(for: state, drawn: diagramLabel))
            focusRingType = .exterior
            NSWorkspace.shared.notificationCenter.addObserver(
                self, selector: #selector(displayOptionsChanged), name: NSWorkspace.accessibilityDisplayOptionsDidChangeNotification, object: nil
            )
        }

        /// Increase Contrast turned on or off: draw the border, and fetch the other colour set.
        @objc private func displayOptionsChanged() {
            needsDisplay = true
            onAppearanceChange?()
        }

        @available(*, unavailable)
        public required init?(coder _: NSCoder) {
            preconditionFailure("MermaidWellView is made in code")
        }

        override public var isFlipped: Bool { true }

        override public var intrinsicContentSize: NSSize {
            Self.size(for: state, width: frame.width, context: context)
        }

        // MARK: Size

        /// The well's size at `width`: a diagram scaled down to fit; failure text wrapped.
        public static func size(for state: MermaidWellState, width: CGFloat, context: RenderContext) -> CGSize {
            let inner = max(width - 2 * padding, 1)
            switch state {
            case .rendering:
                return CGSize(width: width, height: MermaidExtension.placeholderHeight)
            case let .rendered(_, natural):
                return size(forDiagram: natural, width: width)
            case let .failed(source, _, canRetry):
                let layout = failureLayout(source: source, canRetry: canRetry, width: inner, sheet: RenderStyleSheet(context: context))
                return CGSize(width: width, height: layout.height + 2 * padding)
            }
        }

        /// The well around a diagram of this natural size, scaled down to fit `width`.
        public static func size(forDiagram natural: CGSize, width: CGFloat) -> CGSize {
            let scale = min(1, max(width - 2 * padding, 1) / max(natural.width, 1))
            return CGSize(width: width, height: (natural.height * scale).rounded(.up) + 2 * padding)
        }

        private struct FailureLayout {
            var source: NSAttributedString
            var caption: NSAttributedString
            var sourceHeight: CGFloat
            var captionHeight: CGFloat
            var canRetry: Bool
            /// The Try Again button sits under the caption.
            var height: CGFloat { sourceHeight + DS.Space.s + captionHeight + (canRetry ? DS.Space.s + retryHeight : 0) }
        }

        nonisolated static let retryHeight: CGFloat = 22

        /// The plain sentence under a failed diagram. The raw message is not here: it is the tooltip.
        static func caption(canRetry: Bool) -> String {
            canRetry
                ? String(localized: "diagram.failure.renderer", table: "Diagrams", bundle: .module)
                : String(localized: "diagram.failure.invalid", table: "Diagrams", bundle: .module)
        }

        /// The tooltip of a failed diagram: the sentence, then what the diagram tool said.
        static func failureTooltip(message: String, canRetry: Bool) -> String {
            caption(canRetry: canRetry) + "\n" + String(localized: "diagram.failure.detail \(message)", table: "Diagrams", bundle: .module)
        }

        private static func failureLayout(source: String, canRetry: Bool, width: CGFloat, sheet: RenderStyleSheet) -> FailureLayout {
            let sourceText = NSAttributedString(string: source, attributes: [
                .font: sheet.font(.codeBlock),
                .foregroundColor: DSPlatformColor.ds.labelPrimary,
            ])
            let captionText = NSAttributedString(
                string: caption(canRetry: canRetry),
                attributes: [.font: sheet.font(.footnoteBlock), .foregroundColor: DSPlatformColor.ds.labelSecondary]
            )
            let bounds = CGSize(width: width, height: .greatestFiniteMagnitude)
            let options: NSString.DrawingOptions = [.usesLineFragmentOrigin, .usesFontLeading]
            return FailureLayout(
                source: sourceText,
                caption: captionText,
                sourceHeight: sourceText.boundingRect(with: bounds, options: options).height.rounded(.up),
                captionHeight: captionText.boundingRect(with: bounds, options: options).height.rounded(.up),
                canRetry: canRetry
            )
        }

        static func image(for state: MermaidWellState) -> NSImage? {
            guard case let .rendered(pdf, size) = state else { return nil }
            let image = NSImage(data: pdf)
            image?.size = size
            return image
        }

        static func accessibilityLabel(for state: MermaidWellState, drawn: String = String(localized: "diagram.label", table: "Diagrams", bundle: .module)) -> String {
            switch state {
            case .rendering: String(localized: "diagram.rendering", table: "Diagrams", bundle: .module)
            case .rendered: drawn
            case let .failed(_, _, canRetry): caption(canRetry: canRetry)
            }
        }

        // MARK: Drawing

        override public func draw(_: NSRect) {
            DSPlatformColor.ds.bgSunken.setFill()
            NSBezierPath(roundedRect: bounds, xRadius: Self.radius, yRadius: Self.radius).fill()
            ReaderWellBorder.strokeIfNeeded(bounds, radius: Self.radius, appearance: effectiveAppearance, override: contrastOverride)
            let inner = bounds.insetBy(dx: Self.padding, dy: Self.padding)
            switch state {
            case .rendering:
                break
            case let .rendered(_, size):
                guard let image else { return }
                let scale = min(1, inner.width / max(size.width, 1))
                let drawn = CGSize(width: size.width * scale, height: size.height * scale)
                let target = CGRect(x: inner.midX - drawn.width / 2, y: inner.minY, width: drawn.width, height: drawn.height)
                image.draw(in: target, from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: true, hints: nil)
            case let .failed(source, _, canRetry):
                let layout = Self.failureLayout(source: source, canRetry: canRetry, width: inner.width, sheet: sheet)
                let options: NSString.DrawingOptions = [.usesLineFragmentOrigin, .usesFontLeading]
                layout.source.draw(with: CGRect(x: inner.minX, y: inner.minY, width: inner.width, height: layout.sourceHeight), options: options)
                layout.caption.draw(
                    with: CGRect(x: inner.minX, y: inner.minY + layout.sourceHeight + DS.Space.s, width: inner.width, height: layout.captionHeight),
                    options: options
                )
            }
        }

        override public func viewDidChangeEffectiveAppearance() {
            super.viewDidChangeEffectiveAppearance()
            needsDisplay = true
            onAppearanceChange?()
        }

        // MARK: Zoom

        private func configureZoomButton() {
            zoomButton.image = NSImage(systemSymbolName: "arrow.up.left.and.arrow.down.right", accessibilityDescription: String(localized: "diagram.zoom", table: "Diagrams", bundle: .module))
            zoomButton.isBordered = false
            zoomButton.imagePosition = .imageOnly
            zoomButton.contentTintColor = DSPlatformColor.ds.labelSecondary
            zoomButton.toolTip = String(localized: "diagram.zoom", table: "Diagrams", bundle: .module)
            zoomButton.setAccessibilityLabel(String(localized: "diagram.zoom", table: "Diagrams", bundle: .module))
            zoomButton.target = self
            zoomButton.action = #selector(zoomClicked)
            addSubview(zoomButton)
        }

        private func updateZoomButton() {
            if case .rendered = state {
                zoomButton.isHidden = false
            } else {
                zoomButton.isHidden = true
            }
            setAccessibilityLabel(Self.accessibilityLabel(for: state, drawn: diagramLabel))
        }

        // MARK: Progress and failure

        private func configureStateViews() {
            spinner.style = .spinning
            spinner.controlSize = .small
            spinner.isIndeterminate = true
            spinner.isDisplayedWhenStopped = false
            spinner.setAccessibilityElement(false)
            addSubview(spinner)
            progressLabel.stringValue = String(localized: "diagram.drawing", table: "Diagrams", bundle: .module)
            progressLabel.font = sheet.font(.footnoteBlock)
            progressLabel.textColor = DSPlatformColor.ds.labelSecondary
            progressLabel.setAccessibilityElement(false)
            progressLabel.isHidden = true
            addSubview(progressLabel)
            retryButton.title = String(localized: "diagram.retry", table: "Diagrams", bundle: .module)
            retryButton.bezelStyle = .rounded
            retryButton.controlSize = .small
            retryButton.target = self
            retryButton.action = #selector(retryClicked)
            retryButton.toolTip = String(localized: "diagram.retry.tooltip", table: "Diagrams", bundle: .module)
            retryButton.isHidden = true
            addSubview(retryButton)
        }

        /// What shows for the current state: the "Drawing diagram…" note once the wait passes `progressDelay`, the Try
        /// Again button and the tooltip of a failure. A quick draw never flashes a spinner.
        private func updateStateViews() {
            progressTask?.cancel()
            progressTask = nil
            spinner.stopAnimation(nil)
            progressLabel.isHidden = true
            retryButton.isHidden = true
            toolTip = nil
            switch state {
            case .rendering:
                progressTask = Task { @MainActor [weak self] in
                    try? await Task.sleep(for: Self.progressDelay)
                    guard let self, !Task.isCancelled, case .rendering = state else { return }
                    progressLabel.isHidden = false
                    // Reduce Motion: the words stay, the turning spinner does not.
                    if !MotionPolicy.current.reduces { spinner.startAnimation(nil) }
                    needsLayout = true
                }
            case .rendered:
                break
            case let .failed(_, message, canRetry):
                retryButton.isHidden = !canRetry
                toolTip = Self.failureTooltip(message: message, canRetry: canRetry)
                needsLayout = true
            }
        }

        @objc private func retryClicked() {
            onRetry?()
        }

        override public func layout() {
            super.layout()
            let side = DS.Space.xl
            zoomButton.frame = CGRect(x: bounds.maxX - side - DS.Space.s, y: DS.Space.s, width: side, height: side)
            let note = progressLabel.intrinsicContentSize
            let spinnerSide: CGFloat = 16
            let showsSpinner = !MotionPolicy.current.reduces
            let total = note.width + (showsSpinner ? spinnerSide + DS.Space.s : 0)
            let startX = bounds.midX - total / 2
            spinner.frame = CGRect(x: startX, y: bounds.midY - spinnerSide / 2, width: spinnerSide, height: spinnerSide)
            progressLabel.frame = CGRect(
                x: startX + (showsSpinner ? spinnerSide + DS.Space.s : 0), y: bounds.midY - note.height / 2, width: note.width, height: note.height
            )
            if case let .failed(source, _, canRetry) = state, canRetry {
                let inner = bounds.insetBy(dx: Self.padding, dy: Self.padding)
                let layout = Self.failureLayout(source: source, canRetry: true, width: inner.width, sheet: sheet)
                let top = inner.minY + layout.sourceHeight + DS.Space.s + layout.captionHeight + DS.Space.s
                retryButton.sizeToFit()
                retryButton.frame = CGRect(x: inner.minX, y: top, width: retryButton.frame.width, height: Self.retryHeight)
            }
        }

        // MARK: Zoom, copy and keyboard

        @objc private func zoomClicked() {
            onZoom?()
        }

        override public func mouseUp(with event: NSEvent) {
            if case .rendered = state, bounds.contains(convert(event.locationInWindow, from: nil)) {
                onZoom?()
            } else {
                super.mouseUp(with: event)
            }
        }

        override public func accessibilityPerformPress() -> Bool {
            guard case .rendered = state else { return false }
            onZoom?()
            return true
        }

        /// A drawn diagram can take keyboard focus, so Space or Return opens it larger and Command-C copies it.
        override public var acceptsFirstResponder: Bool {
            if case .rendered = state { true } else { false }
        }

        override public func keyDown(with event: NSEvent) {
            if case .rendered = state, [" ", "\r"].contains(event.charactersIgnoringModifiers ?? "") {
                onZoom?()
            } else {
                super.keyDown(with: event)
            }
        }

        override public func drawFocusRingMask() {
            NSBezierPath(roundedRect: bounds, xRadius: Self.radius, yRadius: Self.radius).fill()
        }

        override public var focusRingMaskBounds: NSRect { bounds }

        // MARK: Accessibility actions

        override public func accessibilityCustomActions() -> [NSAccessibilityCustomAction]? {
            guard case .rendered = state else { return nil }
            return [
                NSAccessibilityCustomAction(name: String(localized: "diagram.zoom", table: "Diagrams", bundle: .module)) { [weak self] in
                    self?.onZoom?()
                    return true
                },
                NSAccessibilityCustomAction(name: String(localized: "diagram.copyImage", table: "Diagrams", bundle: .module)) { [weak self] in
                    self?.copyImage()
                    return true
                },
            ]
        }

        override public func accessibilityHelp() -> String? {
            if case .rendered = state { String(localized: "diagram.hint", table: "Diagrams", bundle: .module) } else { nil }
        }

        // MARK: Menu

        override public func menu(for _: NSEvent) -> NSMenu? {
            let menu = NSMenu()
            func add(_ key: String.LocalizationValue, _ action: Selector) {
                menu.addItem(withTitle: String(localized: key, table: "Diagrams", bundle: .module), action: action, keyEquivalent: "").target = self
            }
            switch state {
            case .rendering:
                break
            case .rendered:
                add("diagram.zoom", #selector(zoomClicked))
                menu.addItem(.separator())
                add("diagram.copyImage", #selector(copyImageAction))
                add("diagram.savePDF", #selector(savePDFAction))
            case let .failed(_, _, canRetry):
                if canRetry { add("diagram.retry", #selector(retryClicked)) }
                add("diagram.copyDetails", #selector(copyDetailsAction))
            }
            if !diagramSource.isEmpty {
                add("diagram.copySource", #selector(copySourceAction))
            }
            return menu.items.isEmpty ? nil : menu
        }

        /// The picture as a vector PDF and a sharp PNG, which is what Preview and Notes paste.
        func copyImage() {
            guard case let .rendered(pdf, size) = state else { return }
            let board = NSPasteboard.general
            board.clearContents()
            board.setData(pdf, forType: .pdf)
            if let png = Self.pngData(pdf: pdf, size: size, scale: 2) { board.setData(png, forType: .png) }
        }

        static func pngData(pdf: Data, size: CGSize, scale: CGFloat) -> Data? {
            guard let image = NSImage(data: pdf), size.width > 0, size.height > 0 else { return nil }
            let pixels = CGSize(width: (size.width * scale).rounded(.up), height: (size.height * scale).rounded(.up))
            guard let rep = NSBitmapImageRep(
                bitmapDataPlanes: nil, pixelsWide: Int(pixels.width), pixelsHigh: Int(pixels.height), bitsPerSample: 8,
                samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
            ), let context = NSGraphicsContext(bitmapImageRep: rep) else { return nil }
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = context
            image.draw(in: CGRect(origin: .zero, size: pixels), from: .zero, operation: .sourceOver, fraction: 1)
            NSGraphicsContext.restoreGraphicsState()
            return rep.representation(using: .png, properties: [:])
        }

        private func copyText(_ text: String) {
            let board = NSPasteboard.general
            board.clearContents()
            board.setString(text, forType: .string)
        }

        @objc private func copyImageAction() { copyImage() }
        @objc private func copySourceAction() { copyText(diagramSource) }
        @objc private func copyDetailsAction() {
            if case let .failed(_, message, _) = state { copyText(message) }
        }

        /// Command-C with the diagram focused.
        @objc func copy(_: Any?) { copyImage() }

        @objc private func savePDFAction() {
            guard case let .rendered(pdf, _) = state else { return }
            let panel = NSSavePanel()
            panel.allowedContentTypes = [.pdf]
            panel.nameFieldStringValue = String(localized: "diagram.savePDF.name", table: "Diagrams", bundle: .module) + ".pdf"
            let write: (NSApplication.ModalResponse) -> Void = { response in
                guard response == .OK, let url = panel.url else { return }
                try? pdf.write(to: url, options: .atomic)
            }
            if let window {
                panel.beginSheetModal(for: window, completionHandler: write)
            } else {
                write(panel.runModal())
            }
        }
    }

    /// The 1 pt strong separator that Increase Contrast adds around a well (ENG-13): a well is only a slightly different
    /// grey, which some people cannot see.
    @MainActor
    enum ReaderWellBorder {
        /// True when Increase Contrast is on: the system setting, or a window already in a high-contrast appearance.
        static func isOn(for appearance: NSAppearance, override: Bool? = nil) -> Bool {
            if let override { return override }
            return NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast || appearance.name.rawValue.contains("HighContrast")
        }

        static func strokeIfNeeded(_ rect: CGRect, radius: CGFloat, appearance: NSAppearance, override: Bool? = nil) {
            guard isOn(for: appearance, override: override) else { return }
            let path = NSBezierPath(roundedRect: rect.insetBy(dx: 0.5, dy: 0.5), xRadius: radius, yRadius: radius)
            path.lineWidth = 1
            DSPlatformColor.ds.separatorStrong.setStroke()
            path.stroke()
        }
    }
#endif
