import Foundation

/// The Commands section: every command of the registry that exists in this build and is enabled now, with the menu it
/// is in and its shortcut ("Every menu command is in the palette with its shortcut shown", APP_DESIGN 4.5.18).
@MainActor
enum PaletteCommands {
    /// Ids the palette does not list: itself, and a submenu that has no action of its own.
    private static let hidden: Set<String> = ["global.palette", "go.switchRepository"]

    static func items(in context: CommandContext, lens: LensDefinition) -> [PaletteItem] {
        ShellCommandRegistry.present().compactMap { entry in
            guard !hidden.contains(entry.id), let handler = ShellCommandHandlers.handler(for: entry.id), handler.perform != nil,
                  handler.isEnabled(context)
            else { return nil }
            return PaletteItem(
                id: "command:\(entry.id)", kind: .command, title: title(entry, in: context, lens: lens),
                detail: entry.menu.map(CommandText.menuTitle), shortcut: entry.chord?.display, target: .command(id: entry.id)
            )
        }
    }

    /// The menu's own wording, including the second title of a toggle (Hide Sidebar when it is showing).
    private static func title(_ entry: CommandEntry, in context: CommandContext, lens: LensDefinition) -> String {
        if entry.id == "view.drillList", let named = DrillListCommand.title(context, register: PageNames.currentRegister) { return named }
        let alternate: Bool = switch entry.id {
        case "view.sidebar": context.controlling?.isSidebarVisible ?? true
        case "view.inspector": context.controlling?.inspectorVisible ?? false
        case "view.hypotheses": context.window?.showsHypotheses ?? true
        default: false
        }
        return alternate ? CommandText.title(entry, alternate: true) : CommandText.title(entry, lens: lens)
    }
}
