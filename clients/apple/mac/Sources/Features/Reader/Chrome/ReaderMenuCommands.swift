import PlumbRender
import PlumbShell
import SwiftUI

/// The Reader's menu items (APP_DESIGN 4.7, 4.8), drawn from `ShellCommandRegistry` (the same key chords and titles as
/// the shortcut window) and acting on the focused reader window through `FocusedValues`. Show/Hide Inspector and
/// Show/Hide Hypotheses are the shell's items; the reader window answers them through its `ReaderWindowCommandTarget`.
struct ReaderMenuCommands: Commands {
    @FocusedValue(\.readerWindow) private var window
    /// The System page on screen (b2-24): Show Implementation acts on it when no reader window has the focus.
    @FocusedValue(\.systemCommandTarget) private var system
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(after: .newItem) {
            item("file.openInNewWindow")
        }
        // File > Print… (⌘P), as Preview and Safari (qa-01, APP-12). SwiftUI's own Print item belongs to document apps.
        CommandGroup(replacing: .printItem) {
            printItem
        }
        // Edit > Copy Code: sends `copyCode:` down the responder chain to the reader's text view, which copies the code block
        // at the cursor (ENG-12). Next to the other copy items.
        CommandGroup(after: .pasteboard) {
            copyCodeItem
        }
        // The reader's view choices sit in View beside Sidebar and Inspector, not in a "Reader" submenu that repeats them
        // (qa-01, APP-12): the mode, the claims overlay, the text style and the text size, as Safari's View menu.
        CommandGroup(after: .toolbar) {
            Divider()
            modeItem("view.reader.rendered", .rendered)
            modeItem("view.reader.source", .source)
            modeItem("view.reader.changes", .changesSinceVerified)
            Divider()
            toggleItem("view.reader.claimsLens", isOn: window?.session.claimsLens ?? false)
            Menu(title("view.reader.style")) {
                ForEach(RenderContext.Style.allCases, id: \.self) { style in
                    Toggle(style.localizedName, isOn: Binding(
                        get: { window?.session.context.style == style },
                        set: { _ in window?.setStyle(style) }
                    ))
                    .disabled(!(window?.commandState.canChangeRenderedText ?? false))
                }
            }
            toggleItem("view.reader.wrapCode", isOn: window?.session.context.wrapCode ?? false)
            Divider()
            item("view.actualSize")
            item("view.zoomIn")
            item("view.zoomOut")
        }
        CommandMenu(CommandText.menuTitle(.document)) {
            item("document.verify")
            item("document.statements")
            item("document.showImplementation")
            item("document.openInEditor")
            item("document.revealInFinder")
            item("document.history")
            Divider()
            item("document.goToSuccessor")
            item("reader.nextPin")
            item("reader.previousPin")
        }
    }

    /// Print… acts on the reader window in front, and is off (with a tooltip that says why) until a document is open.
    @ViewBuilder private var printItem: some View {
        let canPrint = window?.commandState.hasDocument ?? false
        if let entry = ShellCommandRegistry.entry("file.print") {
            Button(CommandText.title(entry)) {
                if let window { ReaderPrinting.run(window) }
            }
            .keyboardShortcut(entry.chord?.keyboardShortcut ?? KeyboardShortcut("p"))
            .disabled(!canPrint)
            .help(CommandText.string(canPrint ? "cmd.file.print.help" : "cmd.file.print.help.disabled"))
        }
    }

    /// Copy Code is on while a document is open in its rendered text; it copies nothing when the cursor is not in a code
    /// block (the text view decides, as it owns the selection).
    @ViewBuilder private var copyCodeItem: some View {
        let can = (window?.commandState.hasDocument ?? false) && window?.session.effectiveMode == .rendered
        if let entry = ShellCommandRegistry.entry("edit.copyCode") {
            Button(CommandText.title(entry)) {
                NSApp.sendAction(Selector(("copyCode:")), to: nil, from: nil)
            }
            .keyboardShortcut(entry.chord?.keyboardShortcut ?? KeyboardShortcut("c", modifiers: [.shift, .option, .command]))
            .disabled(!can)
            .help(CommandText.string(can ? "cmd.edit.copyCode.help" : "cmd.edit.copyCode.help.disabled"))
        }
    }

    private func title(_ id: String) -> String {
        ShellCommandRegistry.entry(id).map { CommandText.title($0) } ?? id
    }

    /// What the item does, or, while it is off, why it is off and when it turns on (only the statements item has one).
    private func help(_ id: String) -> String {
        guard id == "document.statements" else { return "" }
        let key: String
        if enabled(id) {
            key = "cmd.document.statements.help"
        } else if let window {
            key = window.commandState.statementsChecked ? "cmd.document.statements.disabledNone" : "cmd.document.statements.disabledChecking"
        } else {
            key = "cmd.document.statements.disabledNoPage"
        }
        return CommandText.string(key)
    }

    private func enabled(_ id: String) -> Bool {
        guard let window else { return id == "document.showImplementation" && (system?.canShowImplementation ?? false) }
        return ReaderCommands.isEnabled(id, window.commandState)
    }

    @ViewBuilder private func item(_ id: String) -> some View {
        let button = Button(title(id)) {
            if let window {
                ReaderCommands.perform(id, in: window)
            } else if id == "document.showImplementation", let system, system.canShowImplementation {
                system.performShowImplementation()
            }
        }
        .disabled(!enabled(id))
        .help(help(id))
        if let chord = ShellCommandRegistry.entry(id)?.chord {
            button.keyboardShortcut(chord.keyboardShortcut)
        } else {
            button
        }
    }

    @ViewBuilder private func modeItem(_ id: String, _ mode: ReaderMode) -> some View {
        let toggle = Toggle(title(id), isOn: Binding(get: { window?.session.effectiveMode == mode }, set: { _ in
            if let window {
                ReaderCommands.perform(id, in: window)
            }
        }))
        .disabled(!enabled(id))
        if let chord = ShellCommandRegistry.entry(id)?.chord {
            toggle.keyboardShortcut(chord.keyboardShortcut)
        } else {
            toggle
        }
    }

    @ViewBuilder private func toggleItem(_ id: String, isOn: Bool) -> some View {
        let toggle = Toggle(title(id), isOn: Binding(get: { isOn }, set: { _ in
            if let window {
                ReaderCommands.perform(id, in: window)
            }
        }))
        .disabled(!enabled(id))
        if let chord = ShellCommandRegistry.entry(id)?.chord {
            toggle.keyboardShortcut(chord.keyboardShortcut)
        } else {
            toggle
        }
    }
}

/// Prints the document a reader window shows (qa-01, APP-12). The reader's own text view is TextKit 2 and must not be
/// switched to TextKit 1, so the print goes through a separate, off-screen TextKit 1 text view holding the same text,
/// laid out at the paper's width in the light appearance (paper is white). Tables and diagrams are views the text view
/// hosts: they print as blank space, a gap listed in handoffs/qa-01.md.
@MainActor
enum ReaderPrinting {
    static func run(_ model: ReaderWindowModel) {
        guard let reader = model.textView, let window = reader.window else { return }
        let operation = makeOperation(text: reader.textContentStorage.attributedString ?? NSAttributedString(), title: model.title)
        operation.runModal(for: window, delegate: nil, didRun: nil, contextInfo: nil)
    }

    /// The print operation for `text`: the system print panel (Preview, Save as PDF) over the paginated text.
    static func makeOperation(text: NSAttributedString, title: String, info base: NSPrintInfo = .shared) -> NSPrintOperation {
        let info = (base.copy() as? NSPrintInfo) ?? NSPrintInfo()
        info.horizontalPagination = .fit
        info.verticalPagination = .automatic
        info.isHorizontallyCentered = false
        info.isVerticallyCentered = false
        let width = max(100, info.paperSize.width - info.leftMargin - info.rightMargin)
        let view = NSTextView(usingTextLayoutManager: false)
        view.appearance = NSAppearance(named: .aqua)
        view.drawsBackground = false
        view.isVerticallyResizable = true
        view.isHorizontallyResizable = false
        view.frame = NSRect(x: 0, y: 0, width: width, height: 100)
        view.textContainer?.containerSize = NSSize(width: width, height: .greatestFiniteMagnitude)
        view.textContainer?.widthTracksTextView = true
        view.textStorage?.setAttributedString(text)
        view.sizeToFit()
        let operation = NSPrintOperation(view: view, printInfo: info)
        operation.jobTitle = title
        operation.showsPrintPanel = true
        operation.showsProgressPanel = true
        return operation
    }
}
