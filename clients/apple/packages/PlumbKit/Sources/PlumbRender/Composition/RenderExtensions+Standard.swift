#if os(macOS)
    import AppKit
    import PlumbClient
    import PlumbDesign

    /// The whole reader as one piece: every block builder, attachment provider and decoration PlumbRender has, in the
    /// order they need each other (APP_DESIGN §10.3). Build one per window, give `extensions` to the `ReaderSession`
    /// (so the render tree is built with the same set) and to the `ReaderScreen`, and `attach(to:)` each text view
    /// the screen makes. The pieces:
    ///
    /// - core: task markers;
    /// - tables, math, Mermaid and code blocks (with the code card decoration);
    /// - callouts, footnotes, `<details>` and their symbols (with the callout card decoration), built with the set
    ///   above so a table or code block inside a callout is the real one;
    /// - the gutter decoration and the code hover controls, which belong to one text view and are added by `attach`.
    @MainActor
    public final class ReaderComposition {
        public let extensions: RenderExtensions
        public let code: CodeBlockSupport
        public let extras: ExtrasSupport
        private let readers: ReaderRegistry

        /// What `attach(to:)` made for one text view; the owner keeps it as long as the view lives.
        public struct Attachments {
            public let gutter: ReaderGutter
            public let presenter: CodeBlockPresenter
        }

        /// - Parameters:
        ///   - onMermaidZoom: the host's sheet for a diagram opened to full size (the reader chrome, m6b-27).
        ///   - mermaid: the diagram renderer (one WebKit page for the process by default).
        ///   - copyCode: where the code block's copy button writes; the pasteboard by default.
        public init(
            mermaid: MermaidRenderer = .shared,
            onMermaidZoom: @escaping @MainActor (MermaidZoomRequest) -> Void = { _ in },
            copyCode: @escaping @MainActor (String) -> Void = CodeBlockPresenter.copyToPasteboard
        ) {
            let registry = ReaderRegistry()
            var base = RenderExtensions.core
            base.install(TableExtension())
            base.install(TableAttachmentProvider())
            base.install(MathExtension())
            base.install(MathAttachmentProvider())
            base.install(MermaidExtension())
            base.install(MermaidAttachmentProvider(renderer: mermaid, onZoom: onMermaidZoom, onMeasured: { attachment, _ in registry.layoutAgain(blockID: attachment.id) }))
            let code = CodeBlockSupport()
            code.install(into: &base)
            let extras = ExtrasSupport(nested: base)
            var all = base
            extras.install(into: &all)
            self.code = code
            self.extras = extras
            self.copyCode = copyCode
            readers = registry
            extensions = all
        }

        private let copyCode: @MainActor (String) -> Void

        /// Connects one text view: the gutter (decoration, hit view, lens), the code hover controls and the callout
        /// host. Overlays then go through `Attachments.gutter`, not `reader.setOverlays`.
        @discardableResult
        public func attach(to reader: ReaderTextView) -> Attachments {
            extras.attach(to: reader)
            let presenter = code.attach(to: reader, copy: copyCode)
            let gutter = ReaderGutter()
            gutter.attach(to: reader)
            readers.add(reader)
            return Attachments(gutter: gutter, presenter: presenter)
        }
    }

    /// The text views of one composition, weakly: a Mermaid diagram that learns its size asks them to lay out again.
    @MainActor
    private final class ReaderRegistry {
        private struct Entry {
            weak var view: ReaderTextView?
        }

        private var entries: [Entry] = []

        func add(_ view: ReaderTextView) {
            entries.removeAll { $0.view == nil }
            entries.append(Entry(view: view))
        }

        /// A diagram learned its size: lay out only its own block again, and keep the line at the top of the window where it
        /// was, so the text under the reader's eye does not jump when a diagram finishes drawing (ENG-06). A view that does
        /// not hold the block (not installed yet) is left alone: it measures the diagram when it gets there.
        func layoutAgain(blockID: String) {
            for case let view? in entries.map(\.view) {
                let manager = view.textLayoutManager
                let range = view.document?.block(id: blockID).flatMap { view.textRange($0.renderedRange) }
                view.keepingScrollPosition {
                    manager.invalidateLayout(for: range ?? manager.documentRange)
                }
                view.layoutViewport()
            }
        }
    }

    public extension RenderExtensions {
        /// The full reader set (see `ReaderComposition`), with no host sheet for zoomed diagrams. A reader that
        /// needs the gutter or the code controls makes a `ReaderComposition` and attaches its views instead.
        @MainActor static var standard: RenderExtensions { ReaderComposition().extensions }
    }
#endif
