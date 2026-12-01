#if os(macOS)
    import SwiftUI

    /// The Thread (APP_DESIGN 4.5.9) as the reader window mounts it in the right half of its split: the implementation
    /// for the section at the reading position, wired to the window's text view so a selected row highlights and scrolls
    /// to the paragraphs that discuss it. The model and the pane stay internal; the chrome (m6b-27) only places this.
    ///
    /// `textView` may arrive after the pane (the text view exists once the document has its first page): until it does,
    /// selecting a row still works but nothing is highlighted.
    public struct ReaderThreadPane: View {
        let session: ReaderSession
        let textView: ReaderTextView?
        @State private var model: ThreadModel

        /// What VoiceOver calls the pane ("The Thread"), for the window's split view pane that holds it.
        public static var accessibilityName: String { ThreadText.string("pane.label", "The Thread") }

        public init(session: ReaderSession, textView: ReaderTextView?) {
            self.session = session
            self.textView = textView
            let model = ThreadModel(session: session)
            if let textView {
                model.textTarget = ThreadTextTarget(textView: textView, session: session)
            }
            _model = State(initialValue: model)
        }

        public var body: some View {
            ThreadPaneView(model: model)
                .task(id: textView.map(ObjectIdentifier.init)) {
                    model.textTarget = textView.map { ThreadTextTarget(textView: $0, session: session) }
                }
        }
    }
#endif
