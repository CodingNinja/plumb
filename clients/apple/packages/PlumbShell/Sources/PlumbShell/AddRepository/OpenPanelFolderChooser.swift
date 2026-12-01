import AppKit

/// The Open panel for a folder, as Finder-style apps show it: a sheet on the frontmost window when there is one
/// (Preview, Xcode's Open), a panel of its own when there is none (the menu bar with every window closed).
struct OpenPanelFolderChooser: FolderChoosing {
    @MainActor
    func chooseFolder() async -> URL? {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = false
        panel.title = AddRepositoryText.string("addrepo.panel.title")
        panel.message = AddRepositoryText.string("addrepo.panel.message")
        panel.prompt = AddRepositoryText.string("addrepo.panel.prompt")
        panel.directoryURL = FileManager.default.homeDirectoryForCurrentUser
        NSApp.activate()
        let response: NSApplication.ModalResponse = await withCheckedContinuation { continuation in
            if let window = NSApp.keyWindow ?? NSApp.mainWindow {
                panel.beginSheetModal(for: window) { continuation.resume(returning: $0) }
            } else {
                panel.begin { continuation.resume(returning: $0) }
            }
        }
        return response == .OK ? panel.url : nil
    }
}
