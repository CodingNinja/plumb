#if os(macOS)
    import AppKit
    import Foundation

    /// The TextKit bridge: a RenderDocument's blocks as the NSAttributedString NSTextContentStorage installs, with an
    /// NSTextAttachment (hosting the installed RenderAttachmentProvider's view) on every attachment character. It is
    /// prepared off the main actor; the main actor only installs it (APP_DESIGN §8.5 rule 4).
    ///
    /// Safety of `@unchecked Sendable` (the one TextKit bridge APP_DESIGN §8.5 rule 1 allows): every stored property is
    /// a `let`. `text` and the attachments inside it are created by `prepare`, which keeps no other reference to them,
    /// and nothing mutates them after `prepare` returns; the value is handed once to the main actor, which installs it
    /// (NSTextContentStorage copies the string) and from then on is the only code that touches the attachments.
    public final class ReaderInstallableText: @unchecked Sendable {
        public let documentID: RenderDocument.ID
        public let context: RenderContext
        /// The first document block this text holds: 0 for a whole document, the installed count for appended pages.
        public let firstBlock: Int
        /// One past the last document block it holds.
        public let endBlock: Int
        /// Where this text starts in the document's installed text (UTF-16).
        public let renderedStart: Int
        let text: NSAttributedString

        private init(documentID: RenderDocument.ID, context: RenderContext, firstBlock: Int, endBlock: Int, renderedStart: Int, text: NSAttributedString) {
            self.documentID = documentID
            self.context = context
            self.firstBlock = firstBlock
            self.endBlock = endBlock
            self.renderedStart = renderedStart
            self.text = text
        }

        /// UTF-16 length of the text.
        public var length: Int { text.length }

        /// Bridges `document.blocks[firstBlock...]` (synchronously, on the caller's executor). An attachment character
        /// whose kind has no installed provider stays a bare attachment character, which draws nothing.
        public static func prepare(
            _ document: RenderDocument,
            fromBlock firstBlock: Int = 0,
            context: RenderContext,
            extensions: RenderExtensions
        ) throws -> ReaderInstallableText {
            let first = min(max(0, firstBlock), document.blocks.count)
            let blocks = document.blocks[first...]
            let text = NSMutableAttributedString()
            for block in blocks {
                try text.append(NSAttributedString(block.text, including: \.plumb))
            }
            attachProviders(in: text, context: context, extensions: extensions)
            return ReaderInstallableText(
                documentID: document.id,
                context: context,
                firstBlock: first,
                endBlock: document.blocks.count,
                renderedStart: blocks.first?.renderedRange.lowerBound ?? document.renderedLength,
                text: text
            )
        }

        /// Bridges off the main actor (a nonisolated async function runs on the global executor).
        public static func prepared(
            _ document: RenderDocument,
            fromBlock firstBlock: Int = 0,
            context: RenderContext,
            extensions: RenderExtensions
        ) async throws -> ReaderInstallableText {
            try prepare(document, fromBlock: firstBlock, context: context, extensions: extensions)
        }

        static let attachmentKey = NSAttributedString.Key(AttributeScopes.PlumbAttributes.AttachmentAttribute.name)

        private static func attachProviders(in text: NSMutableAttributedString, context: RenderContext, extensions: RenderExtensions) {
            var found: [(NSRange, ReaderTextAttachment)] = []
            text.enumerateAttribute(attachmentKey, in: NSRange(location: 0, length: text.length)) { value, range, _ in
                guard let descriptor = value as? AttachmentDescriptor, let provider = extensions.provider(for: descriptor.kind) else {
                    return
                }
                found.append((range, ReaderTextAttachment(descriptor: descriptor, provider: provider, renderContext: context)))
            }
            for (range, attachment) in found {
                text.addAttribute(.attachment, value: attachment, range: range)
            }
        }
    }
#endif
