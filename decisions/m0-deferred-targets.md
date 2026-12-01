### m0-deferred-targets · 2026-11-13 · M0 · Targets and package links deferred to their milestone
Context: BUILD_PROMPT §5 lists PlumbWidget, plumb-eval and DesignLint as Xcode targets in project.yml.
Decision: M0 generates Plumb, plumb-cli, plumb-hook, PlumbTests, PlumbMacUITests, PlumbCompanion, PlumbCompanionTests, PlumbCompanionUITests. PlumbWidget arrives in M13 (widgets are ship-if-green) and plumb-eval in M9 (the harness). DesignLint is a SwiftPM tool at tools/DesignLint, run by `make lint`. Companion.entitlements exists but is attached in M10/M11.
Why: A target with no real code would be a placeholder (non-negotiable 7).
Revisit if: the PO wants the widget earlier.
