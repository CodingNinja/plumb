import Foundation
@testable import PlumbDesign
@testable import PlumbRender
@testable import PlumbShell
import Testing

/// pp-07/17/18/19: one name for one thing, wherever it shows. PlumbKit (the reader and the design system) cannot import
/// PlumbShell, so it keeps its own copies of a few names; these tests keep every copy equal to the app's one table
/// (`PageNames`, `CommandText`) in both registers, and keep the three packages choosing the register the same way.
@Suite("Plain names agree across packages")
struct PlainNamesAgreeTests {
    private static let registers: [WordRegister] = [.technical, .plain]

    private static func reader(_ register: WordRegister) -> ReaderWording { register == .plain ? .plain : .technical }
    private static func design(_ register: WordRegister) -> DSWording { register == .plain ? .plain : .technical }

    @Test("the reader, the design system and the app read the same stored profile key")
    func oneKey() {
        #expect(ProfileDefaults.key == ReaderWording.profileKey)
        #expect(ProfileDefaults.key == DSWording.profileKey)
    }

    @Test("every stored profile value picks the same register in all three packages, a missing or odd one the reader's")
    func oneRegisterPerProfile() {
        for raw in ["developer", "reader", "", "Developer", "something else"] {
            let app = PageNames.register(profile: raw)
            #expect(Self.reader(app) == ReaderWording(profileRawValue: raw), "reader, \(raw)")
            #expect(Self.design(app) == DSWording(profileRawValue: raw), "design, \(raw)")
        }
        #expect(ReaderWording(profileRawValue: nil) == .plain)
        #expect(DSWording(profileRawValue: nil) == .plain)
        #expect(PageNames.register(profile: "developer") == .technical)
        #expect(PageNames.register(profile: "reader") == .plain)
    }

    @Test("the reader's Findings tab and the Findings page have one name in each register")
    func findingsName() {
        #expect(PageNames.string(of: .findings(nil), register: .technical) == "Findings")
        #expect(PageNames.string(of: .findings(nil), register: .plain) == "Things to check")
        for register in Self.registers {
            #expect(Self.reader(register).findingsName == PageNames.string(of: .findings(nil), register: register), "\(register)")
        }
    }

    @Test("the inspector section the design system titles Findings takes the app's name for it, and no other section changes")
    func inspectorSectionTakesThePageName() {
        for register in Self.registers {
            let name = PageNames.string(of: .findings(nil), register: register)
            #expect(InspectorSectionKind.findings.title(findingsPageName: name) == name)
        }
        #expect(InspectorSectionKind.findings.title(findingsPageName: nil) == InspectorSectionKind.findings.title)
        #expect(InspectorSectionKind.history.title(findingsPageName: "Things to check") == InspectorSectionKind.history.title)
    }

    @Test("the copy command is called the same in the menu, the reader and a finding card: AI Agent or AI Assistant")
    func copyForAI() {
        #expect(CommandText.copyForAI(register: .technical) == "Copy for an AI Agent")
        #expect(CommandText.copyForAI(register: .plain) == "Copy for an AI Assistant")
        for register in Self.registers {
            let menu = CommandText.copyForAI(register: register)
            #expect(Self.reader(register).copyForAI == menu, "reader, \(register)")
            let card = FindingCardActions(copyFixPrompt: {}).supplied(wording: Self.design(register))
            #expect(card.first?.title == menu, "finding card, \(register)")
        }
    }

    @Test("a reader never meets 'agent' in a name or a tooltip the reader shows, and a developer never meets 'assistant'")
    func registersStayApart() {
        let plain = Self.reader(.plain)
        let technical = Self.reader(.technical)
        for text in [plain.copyForAI, plain.fixCopiedNotice, plain.findingsName, plain.actorAgent, plain.basisAttested] {
            #expect(!text.lowercased().contains("agent"), "\(text)")
        }
        for text in [technical.copyForAI, technical.fixCopiedNotice] {
            #expect(!text.contains("ssistant"), "\(text)")
        }
        #expect(plain.actorAgent == "AI assistant")
        #expect(technical.actorAgent == "Agent")
    }

    // MARK: pp-19: Copy for an AI Agent in the menu

    @Test("Edit > Copy for an AI Agent is ⇧⌘C (P also works), in the Edit menu, and a reader's menu says Assistant")
    func theCopyCommand() throws {
        let entry = try #require(ShellCommandRegistry.entry("edit.copyForAI"))
        #expect(entry.menu == .edit)
        #expect(entry.chord?.display == "⇧⌘C")
        #expect(entry.chords.map(\.display).first == "⇧⌘C")
        #expect(entry.chords.count == 2, "⇧⌘C and the list key P")
        try #require(ShellText.isCompiled(table: "Commands"), "run through make test-shell, which compiles the catalogs")
        #expect(CommandText.title(entry, register: .technical) == "Copy for an AI Agent")
        #expect(CommandText.title(entry, register: .plain) == "Copy for an AI Assistant")
        // What it does is said where the item is: enabled and disabled, in both wordings.
        for register in Self.registers {
            for enabled in [true, false] {
                let help = CommandText.help(entry, enabled: enabled, register: register)
                #expect(!help.isEmpty, "\(register) enabled=\(enabled)")
                #expect(help.contains(register == .plain ? "AI assistant" : "AI agent"), "\(help)")
            }
        }
    }

    @Test("the keyboard shortcut ⇧⌘C is bound once in the whole registry")
    func chordIsUnique() {
        let owners = ShellCommandRegistry.all.filter { $0.chords.contains { $0.display == "⇧⌘C" } }.map(\.id)
        #expect(owners == ["edit.copyForAI"])
    }
}
