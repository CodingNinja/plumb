import SwiftUI

struct IndexingActivityKey: FocusedValueKey {
    typealias Value = IndexActivityModel
}

extension FocusedValues {
    /// The focused window's indexing activity popover, for Window > Indexing Activity.
    var indexingActivity: IndexActivityModel? {
        get { self[IndexingActivityKey.self] }
        set { self[IndexingActivityKey.self] = newValue }
    }
}

/// Window > Indexing Activity (⌥⌘L, like Safari's Downloads): shows or hides the focused window's indexing activity
/// popover. It lives in this one small type so the shell's command table needs one line to draw it.
public struct IndexingActivityCommands: Commands {
    @FocusedValue(\.indexingActivity) private var activity

    public init() {}

    public var body: some Commands {
        CommandGroup(before: .windowList) {
            if let entry = ShellCommandRegistry.entry("window.indexingActivity") {
                let button = Button(CommandText.title(entry)) { activity?.toggle() }
                    .disabled(activity == nil)
                if let chord = entry.chord {
                    button.keyboardShortcut(chord.keyboardShortcut)
                } else {
                    button
                }
            }
        }
    }
}
