import CoreGraphics
import Foundation
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

/// What the host needs to present a diagram larger (the "zoom" action of APP_DESIGN §10.3): the host shows it in a
/// sheet. The PDF is the one drawn in the well, so the sheet shows the same theme.
public struct MermaidZoomRequest: Sendable, Equatable {
    public var blockID: String
    public var source: String
    public var pdf: Data
    public var size: CGSize
}

/// Draws `.mermaid` attachments: a `MermaidWellView` that renders its diagram through `MermaidRenderer` in the theme
/// of the view's appearance, and falls back to the honest failure caption. One provider per reader; it remembers the
/// measured size of each diagram so layout settles after the first render.
@MainActor
public final class MermaidAttachmentProvider: RenderAttachmentProvider {
    public nonisolated let kind = AttachmentKind.mermaid

    private let renderer: MermaidRenderer
    private let onZoom: @MainActor (MermaidZoomRequest) -> Void
    /// Told when a diagram's natural size is known, so the reader can lay the attachment out again.
    private let onMeasured: @MainActor (AttachmentDescriptor, CGSize) -> Void
    private var measured: [String: CGSize] = [:]
    private var sizeKeys: [String: String] = [:]
    private var diagrams: [String: MermaidDiagram] = [:]
    private var diagramOrder: [String] = []
    private static let memoryLimit = 24

    public init(
        renderer: MermaidRenderer = .shared,
        onZoom: @escaping @MainActor (MermaidZoomRequest) -> Void,
        onMeasured: @escaping @MainActor (AttachmentDescriptor, CGSize) -> Void = { _, _ in }
    ) {
        self.renderer = renderer
        self.onZoom = onZoom
        self.onMeasured = onMeasured
    }

    public func size(for attachment: AttachmentDescriptor, width: CGFloat, context: RenderContext) -> CGSize {
        #if os(macOS)
            // Room is reserved before the picture exists: the size measured in this session, else the size the diagram
            // had last time (kept beside its cached picture), so the text below does not move when it finishes (ENG-06).
            if let natural = measured[attachment.id] ?? reservedSize(for: attachment, context: context) {
                return MermaidWellView.size(forDiagram: natural, width: width)
            }
        #endif
        return CGSize(width: width, height: attachment.sizeHint?.height ?? MermaidExtension.placeholderHeight)
    }

    #if os(macOS)
        private func fontSize(for context: RenderContext) -> CGFloat {
            MermaidTheme.fontSize(forReaderBaseSize: context.baseSize)
        }

        private func sizeKey(for attachment: AttachmentDescriptor, context: RenderContext) -> String? {
            guard let diagram = attachment.mermaidSource else { return nil }
            let font = fontSize(for: context)
            let memo = "\(attachment.id)@\(font)"
            if let known = sizeKeys[memo] { return known }
            let key = MermaidRenderer.sizeKey(source: diagram.source, fontSize: font)
            sizeKeys[memo] = key
            return key
        }

        private func reservedSize(for attachment: AttachmentDescriptor, context: RenderContext) -> CGSize? {
            sizeKey(for: attachment, context: context).flatMap { renderer.knownSize(sizeKey: $0) }
        }

        /// The colours for this well: its appearance, and the high-contrast set when Increase Contrast is on (ENG-13).
        private func theme(for well: MermaidWellView, context: RenderContext) -> MermaidTheme {
            MermaidTheme(
                variant: MermaidTheme.variant(dark: well.effectiveAppearance.isDark, increaseContrast: ReaderWellBorder.isOn(for: well.effectiveAppearance)),
                fontSize: fontSize(for: context)
            )
        }

        public func makeView(for attachment: AttachmentDescriptor, context: RenderContext) -> NSView {
            let width = attachment.sizeHint?.width ?? DS.Reader.wideMeasure
            guard let diagram = attachment.mermaidSource else {
                return MermaidWellView(state: .failed(source: "", message: "this attachment is not a diagram", canRetry: false), context: context, width: width)
            }
            // A diagram drawn before (in this theme) is in the well from the first frame: scrolling away and back never
            // shows an empty box (ENG-04).
            let well = MermaidWellView(state: .rendering, context: context, width: width)
            well.diagramSource = diagram.source
            well.diagramLabel = MermaidDescription.label(for: diagram.source)
            if let remembered = remembered(source: diagram.source, theme: theme(for: well, context: context)) {
                well.state = .rendered(pdf: remembered.pdf, size: remembered.size)
            }
            let load: @MainActor () -> Void = { [weak well, weak self] in
                guard let well, let self else { return }
                let theme = theme(for: well, context: context)
                // The other colour set may already be in memory; show it at once. Otherwise the old picture stays until
                // the new one lands, rather than flashing empty.
                if let known = remembered(source: diagram.source, theme: theme) {
                    well.state = .rendered(pdf: known.pdf, size: known.size)
                    return
                }
                Task { @MainActor [weak well] in
                    await self.show(source: diagram.source, theme: theme, attachment: attachment, context: context, in: well)
                }
            }
            well.onAppearanceChange = load
            well.onRetry = { [weak well] in
                well?.state = .rendering
                load()
            }
            well.onZoom = { [weak well, weak self] in
                guard let self, let well, case let .rendered(pdf, size) = well.state else { return }
                onZoom(MermaidZoomRequest(blockID: attachment.id, source: diagram.source, pdf: pdf, size: size))
            }
            load()
            return well
        }

        private func remembered(source: String, theme: MermaidTheme) -> MermaidDiagram? {
            diagrams[MermaidRenderer.cacheKey(source: source, theme: theme)]
        }

        private func show(source: String, theme: MermaidTheme, attachment: AttachmentDescriptor, context: RenderContext, in well: MermaidWellView?) async {
            let state: MermaidWellState
            do {
                let key = MermaidRenderer.cacheKey(source: source, theme: theme)
                let diagram: MermaidDiagram
                if let remembered = diagrams[key] {
                    diagram = remembered
                } else {
                    diagram = try await renderer.render(source: source, theme: theme)
                    remember(diagram, key: key)
                }
                state = .rendered(pdf: diagram.pdf, size: diagram.size)
                // Only a size different from the one the layout reserved needs the text laid out again.
                let reserved = measured[attachment.id] ?? reservedSize(for: attachment, context: context)
                measured[attachment.id] = diagram.size
                if let sizeKey = sizeKey(for: attachment, context: context) {
                    renderer.rememberSize(diagram.size, sizeKey: sizeKey)
                }
                if reserved != diagram.size {
                    onMeasured(attachment, diagram.size)
                }
            } catch let error as MermaidError {
                state = .failed(source: source, message: error.message, canRetry: error.canRetry)
            } catch {
                state = .failed(source: source, message: error.localizedDescription, canRetry: true)
            }
            well?.state = state
        }

        private func remember(_ diagram: MermaidDiagram, key: String) {
            if diagrams[key] == nil {
                diagramOrder.append(key)
            }
            diagrams[key] = diagram
            while diagramOrder.count > Self.memoryLimit {
                diagrams[diagramOrder.removeFirst()] = nil
            }
        }
    #endif
}

#if os(macOS)
    extension NSAppearance {
        /// True for the dark appearances.
        var isDark: Bool {
            bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        }
    }
#endif
