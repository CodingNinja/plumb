#if os(macOS)
    import AppKit

    /// An attachment character's NSTextAttachment: TextKit 2 asks it for a view provider, which hosts the installed
    /// RenderAttachmentProvider's view (APP_DESIGN §10.3: attachment view providers, never NSTextTable).
    final class ReaderTextAttachment: NSTextAttachment {
        let descriptor: AttachmentDescriptor
        let provider: any RenderAttachmentProvider
        let renderContext: RenderContext

        init(descriptor: AttachmentDescriptor, provider: any RenderAttachmentProvider, renderContext: RenderContext) {
            self.descriptor = descriptor
            self.provider = provider
            self.renderContext = renderContext
            super.init(data: nil, ofType: nil)
            allowsTextAttachmentView = true
        }

        /// Reader attachments are built from a RenderDocument, never decoded from an archive.
        required init?(coder _: NSCoder) {
            nil
        }

        override func viewProvider(for parentView: NSView?, location: any NSTextLocation, textContainer: NSTextContainer?) -> NSTextAttachmentViewProvider? {
            let viewProvider = ReaderAttachmentViewProvider(
                textAttachment: self,
                parentView: parentView,
                textLayoutManager: textContainer?.textLayoutManager,
                location: location
            )
            viewProvider.tracksTextAttachmentViewBounds = true
            return viewProvider
        }

        /// Block attachments take the wide measure's height and the line's width (their view overhangs to the wide
        /// measure); inline ones sit on the line, centred on the cap height.
        func bounds(attributes: [NSAttributedString.Key: Any], textContainer: NSTextContainer?, proposedLineFragment: CGRect) -> CGRect {
            let layout = (textContainer as? ReaderTextContainer)?.surface.layout
            let size: CGSize
            switch descriptor.placement {
            case .block:
                let width = layout?.wideMeasure ?? proposedLineFragment.width
                size = measuredSize(width: width)
                return CGRect(x: 0, y: 0, width: proposedLineFragment.width, height: size.height)
            case .inline:
                size = measuredSize(width: proposedLineFragment.width)
                if let descent = baselineDescent() {
                    // Aligned to the text baseline: the attachment's bounds carry the descent below it.
                    return CGRect(x: 0, y: -descent, width: size.width, height: size.height)
                }
                let capHeight = (attributes[.font] as? NSFont)?.capHeight ?? size.height
                return CGRect(x: 0, y: ((capHeight - size.height) / 2).rounded(), width: size.width, height: size.height)
            }
        }

        /// How far an inline attachment hangs below the baseline, for a provider that aligns to it (inline math).
        private func baselineDescent() -> CGFloat? {
            guard Thread.isMainThread, let baseline = provider as? any InlineBaselineProviding else { return nil }
            let descriptor = descriptor, context = renderContext
            return MainActor.assumeIsolated {
                baseline.baselineDescent(for: descriptor, context: context)
            }
        }

        /// The provider sizes on the main actor; TextKit lays the reader out there. Off the main actor (never for
        /// the reader's NSTextView) the descriptor's hint keeps the line from collapsing.
        private func measuredSize(width: CGFloat) -> CGSize {
            guard Thread.isMainThread else {
                return descriptor.sizeHint ?? .zero
            }
            let provider = provider, descriptor = descriptor, context = renderContext
            return MainActor.assumeIsolated {
                provider.size(for: descriptor, width: width, context: context)
            }
        }
    }

    final class ReaderAttachmentViewProvider: NSTextAttachmentViewProvider {
        override func loadView() {
            guard Thread.isMainThread, let attachment = textAttachment as? ReaderTextAttachment else {
                super.loadView()
                return
            }
            let provider = attachment.provider, descriptor = attachment.descriptor, context = attachment.renderContext
            // Safety: TextKit loads attachment views on the main thread (checked above) and assumeIsolated runs its
            // closure synchronously on that thread, so the view provider never crosses threads.
            nonisolated(unsafe) let viewProvider = self
            MainActor.assumeIsolated {
                let content = provider.makeView(for: descriptor, context: context)
                viewProvider.view = ReaderAttachmentHostView(content: content, placement: descriptor.placement, attachmentID: descriptor.id)
            }
        }

        override func attachmentBounds(
            for attributes: [NSAttributedString.Key: Any],
            location _: any NSTextLocation,
            textContainer: NSTextContainer?,
            proposedLineFragment: CGRect,
            position _: CGPoint
        ) -> CGRect {
            guard let attachment = textAttachment as? ReaderTextAttachment else {
                return .zero
            }
            return attachment.bounds(attributes: attributes, textContainer: textContainer, proposedLineFragment: proposedLineFragment)
        }
    }

    /// Hosts a provider's view in the slot TextKit gives the attachment. A block attachment's slot is the line's
    /// width; its content overhangs to the wide measure, centred on the column, and the reader's text view routes
    /// clicks in the overhang to it.
    final class ReaderAttachmentHostView: NSView {
        let content: NSView
        let placement: AttachmentDescriptor.Placement
        let attachmentID: String

        init(content: NSView, placement: AttachmentDescriptor.Placement, attachmentID: String) {
            self.content = content
            self.placement = placement
            self.attachmentID = attachmentID
            super.init(frame: .zero)
            clipsToBounds = false
            content.translatesAutoresizingMaskIntoConstraints = true
            addSubview(content)
        }

        /// Built only by the view provider.
        required init?(coder _: NSCoder) {
            nil
        }

        override var isFlipped: Bool { true }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            readerTextView?.register(self)
            needsLayout = true
        }

        var readerTextView: ReaderNSTextView? {
            var view = superview
            while let current = view {
                if let reader = current as? ReaderNSTextView {
                    return reader
                }
                view = current.superview
            }
            return nil
        }

        override func layout() {
            super.layout()
            guard placement == .block, let reader = readerTextView, let layout = reader.surface?.layout else {
                content.frame = bounds
                return
            }
            // The column's left edge in the text view is the container origin; the wide block is centred on it.
            let originInReader = convert(CGPoint.zero, to: reader)
            let wideMinX = reader.textContainerOrigin.x + (layout.wideMinX - layout.columnMinX)
            content.frame = CGRect(x: wideMinX - originInReader.x, y: 0, width: layout.wideMeasure, height: bounds.height)
        }
    }
#endif
