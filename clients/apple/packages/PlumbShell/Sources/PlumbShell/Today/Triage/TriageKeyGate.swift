/// Whether single-key triage (C V H E X S P ? ␣ ⌫ J K and the ⌥E variants) may act (APP_DESIGN 4.5.3, 4.7, 5.11):
/// only while a card has keyboard focus, never while a list is in type-to-select, while VoiceOver quick nav is on, or
/// while a text field has focus. A pure value so the whole truth table is testable.
public struct TriageKeyGate: Hashable, Sendable {
    public var cardHasFocus: Bool
    public var listTypeSelectActive: Bool
    public var voiceOverQuickNav: Bool
    public var textInputActive: Bool

    public init(cardHasFocus: Bool, listTypeSelectActive: Bool, voiceOverQuickNav: Bool, textInputActive: Bool) {
        self.cardHasFocus = cardHasFocus
        self.listTypeSelectActive = listTypeSelectActive
        self.voiceOverQuickNav = voiceOverQuickNav
        self.textInputActive = textInputActive
    }

    /// True only when a card has focus and none of the three inertness conditions holds.
    public var isEnabled: Bool {
        Self.isEnabled(
            cardHasFocus: cardHasFocus,
            listTypeSelectActive: listTypeSelectActive,
            voiceOverQuickNav: voiceOverQuickNav,
            textInputActive: textInputActive
        )
    }

    public static func isEnabled(cardHasFocus: Bool, listTypeSelectActive: Bool, voiceOverQuickNav: Bool, textInputActive: Bool) -> Bool {
        cardHasFocus && !listTypeSelectActive && !voiceOverQuickNav && !textInputActive
    }

    /// Keys that are not single letters (↑ ↓ ⇧↑ ⇧↓ ↩ ⌘E) are list keys: they need a focused card and no text field,
    /// but stay live under VoiceOver quick nav and type-to-select, like any list's arrows.
    public var listKeysEnabled: Bool {
        cardHasFocus && !textInputActive
    }
}

/// Type-to-select of the Today list (APP_DESIGN 4.7): the list reports its own type-select, or a letter typed into
/// the list within `window` seconds of the previous one starts it. It stays active until `window` seconds after the
/// last letter. Times come from the injected clock.
public struct TypeSelectTracker: Hashable, Sendable {
    /// Seconds between letters that still count as one typed prefix.
    public static let window: Double = 1

    private var lastLetter: Double?
    private var activeUntil: Double?

    public init() {}

    /// A letter reached the list (it was not a triage key, or the keys were inert).
    public mutating func noteListLetter(at time: Double) {
        if let lastLetter, time - lastLetter <= Self.window {
            activeUntil = time + Self.window
        }
        lastLetter = time
    }

    /// The list's own type-select callback fired.
    public mutating func noteTypeSelect(at time: Double) {
        lastLetter = time
        activeUntil = time + Self.window
    }

    /// A letter typed at `time` would continue a typed prefix (the previous letter was within `window`).
    public func continues(at time: Double) -> Bool {
        lastLetter.map { time - $0 <= Self.window } ?? false
    }

    public func isActive(at time: Double) -> Bool {
        activeUntil.map { time < $0 } ?? false
    }
}
