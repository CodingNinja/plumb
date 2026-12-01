# m7a-09: VoiceOver quick nav is treated as "VoiceOver running"

**Context.** APP_DESIGN 4.5.3, 4.7 and 5.11 make single-letter triage keys inert "while VoiceOver quick nav is on". BUILD_PROMPT §4 (API honesty) asks to check the SDK before relying on a signal.

**What the SDK offers** (checked in MacOSX.sdk, AppKit headers, 2026-11-25):
- `NSWorkspace.isVoiceOverEnabled` (`NSAccessibility.h`, macOS 10.13): "Indicates if VoiceOver is currently running. This is observable through KVO."
- No public API, notification or accessibility attribute reports VoiceOver *quick nav* (grep for QuickNav / quick nav in AppKit and Accessibility headers finds nothing). Quick nav is VoiceOver's own key mode and is not observable by an app.

**Decision.** `AccessibilityState.quickNavActive` is `voiceOverRunning || simulateQuickNav`. `AccessibilityState.system(launchOptions:)` reads `NSWorkspace.shared.isVoiceOverEnabled` and follows it with KVO (`observe(\.isVoiceOverEnabled)`); `-PlumbSimulateQuickNav YES` (Debug only, already parsed by `ShellLaunchOptions`) forces it on for UI tests. While it is on, `TriageKeyGate` makes every single key inert (letters, ?, ␣, ⌫, ⌥E variants); arrows, ↩ and ⌘E stay live. The same actions stay reachable: `TriageController.availableActions` feeds the Judge menu (FocusedValue) and the card's accessibility actions, with names from `TriageActionText` (also the Voice Control input labels).

**Why.** A VoiceOver user who is not in quick nav loses only the bare letters, which VoiceOver itself may claim; every action stays one menu or rotor away. Guessing quick nav from key events would be unreliable and could steal typing.

**Revisit if** a macOS SDK adds a quick-nav signal, or VoiceOver users report the inert letters as a regression (then offer a setting).
