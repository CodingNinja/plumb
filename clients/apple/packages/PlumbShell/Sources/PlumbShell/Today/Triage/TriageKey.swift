import PlumbClient

/// One key press as the Today view reports it: the key with modifiers stripped (AppKit's
/// `charactersIgnoringModifiers`, so ⌥E arrives as `e` with `.option`, not as a dead key) and the modifiers held.
public struct TriageKeyPress: Hashable, Sendable {
    public enum Key: Hashable, Sendable {
        /// A printable character, compared case-insensitively.
        case character(Character)
        case upArrow
        case downArrow
        case returnKey
        case deleteBackward
        case space
    }

    public struct Modifiers: OptionSet, Hashable, Sendable {
        public let rawValue: Int

        public init(rawValue: Int) {
            self.rawValue = rawValue
        }

        public static let shift = Modifiers(rawValue: 1 << 0)
        public static let option = Modifiers(rawValue: 1 << 1)
        public static let command = Modifiers(rawValue: 1 << 2)
        public static let control = Modifiers(rawValue: 1 << 3)
    }

    public var key: Key
    public var modifiers: Modifiers

    public init(_ key: Key, modifiers: Modifiers = []) {
        self.key = key
        self.modifiers = modifiers
    }

    /// A character key, for example `TriageKeyPress("c")` or `TriageKeyPress("e", modifiers: .option)`.
    public init(_ character: Character, modifiers: Modifiers = []) {
        self.init(.character(character), modifiers: modifiers)
    }

    /// True for a letter typed without ⌘ or ⌃: what a list's type-to-select would receive.
    public var isTypedLetter: Bool {
        guard case let .character(character) = key else { return false }
        return character.isLetter && modifiers.isDisjoint(with: [.command, .control])
    }

    /// True for the single keys the gate guards (letters, ?, ␣, ⌫, ⌥E); the rest (↑ ↓ ↩ ⌘E) are list keys
    /// (`TriageKeyGate.listKeysEnabled`).
    public var isSingleKey: Bool {
        switch key {
        case .upArrow, .downArrow, .returnKey: false
        case .character: !modifiers.contains(.command)
        case .deleteBackward, .space: true
        }
    }

    /// The command this key means in triage (APP_DESIGN 4.5.3, 4.7), or nil when it means nothing there.
    public var command: TriageCommand? {
        switch key {
        case .upArrow:
            return modifiers == .shift ? .extendPrevious : modifiers.isEmpty ? .previous : nil
        case .downArrow:
            return modifiers == .shift ? .extendNext : modifiers.isEmpty ? .next : nil
        case .returnKey:
            return modifiers.isEmpty ? .open : nil
        case .deleteBackward:
            return modifiers.isEmpty ? .judge(.dismiss, .item) : nil
        case .space:
            return modifiers.isEmpty ? .peek : nil
        case let .character(character):
            return Self.command(for: Character(character.lowercased()), modifiers: modifiers)
        }
    }

    private static func command(for character: Character, modifiers: Modifiers) -> TriageCommand? {
        if character == "?" {
            // ? is ⇧/ on most layouts: shift is part of the character.
            return modifiers.subtracting(.shift).isEmpty ? .why : nil
        }
        if modifiers == .command {
            return character == "e" ? .openInEditor : nil
        }
        if character == "e" {
            switch modifiers {
            case []: return .judge(.intentional, .item)
            case .option: return .judge(.intentional, .document)
            case [.shift, .option]: return .judge(.intentional, .docsLikeThis)
            default: return nil
            }
        }
        guard modifiers.isEmpty else { return nil }
        switch character {
        case "c": return .judge(.confirm, .item)
        case "v": return .judge(.verifiedCorrect, .item)
        case "h": return .judge(.historical, .item)
        case "x": return .judge(.dismiss, .item)
        case "s": return .judge(.suspected, .item)
        case "p": return .copyFixPrompt
        case "j": return .next
        case "k": return .previous
        default: return nil
        }
    }
}

/// What a triage key does.
public enum TriageCommand: Hashable, Sendable {
    /// A judgment key: C V H E X ⌫ S, and ⌥E / ⇧⌥E with their extents.
    case judge(TodayAction, JudgmentExtent)
    /// P.
    case copyFixPrompt
    /// ?: layer 2.
    case why
    /// ␣: layer 3.
    case peek
    /// ⌘E.
    case openInEditor
    /// ↩.
    case open
    /// ↓ or J.
    case next
    /// ↑ or K.
    case previous
    /// ⇧↓.
    case extendNext
    /// ⇧↑.
    case extendPrevious
}
