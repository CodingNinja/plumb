### m0-target-and-module-names · 2026-11-13 · M0 · Xcode target `plumb-cli` and iOS module `PlumbCompanionApp`
Context: §8.4.2 names the CLI target `plumb` and the iOS app target `PlumbCompanion`.
Decision: The CLI target is `plumb-cli` with PRODUCT_NAME `plumb`. The iOS app keeps PRODUCT_NAME `PlumbCompanion` (PlumbCompanion.app) but its module is `PlumbCompanionApp`.
Why: (1) Targets `Plumb` and `plumb` share one intermediates folder on case-insensitive APFS and the Plumb target compiled the CLI's main.swift. (2) The iOS app module and the PlumbKit `PlumbCompanion` library had the same module name ('Multiple commands produce ...swiftmodule').
Revisit if: never: the collisions are structural.
