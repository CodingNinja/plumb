# fp-55j: One Reduce Motion policy in PlumbDesign, with a test hook, and the design components use it
Next step: wait for the answer
Status: blocked: fp-55j a2 cannot pass on macOS: BSD wc -l pads the count (' 0') so 'grep -qx 0' never matches, though the grep finds 0 files; please change the check to '... | wc -l | tr -d " " | grep -qx 0' (or use grep -c / test). Work is done and a1 passes.

## Done
- New Tokens/MotionPolicy.swift: `MotionPolicy` (full / reduce, `animation()` nil under Reduce Motion, `crossfaded()`, `transition()`), environment value `\.motionPolicy`, static test hook `MotionPolicy.override` (beats dsOverrides, which beat the system setting), `MotionPolicy.current` for code with no view (NSWorkspace read lives only here), and `DS.Motion.animation(_:)`.
- Migrated every PlumbDesign reader: DSAppearance (reduceMotion now comes from the policy), DSMotion (dsAnimation), DSCardSurface, InspectorSection, FreshnessRing. FreshnessRing.fillAnimation(reduceMotion:) keeps its signature (an existing test calls it).
- Tests: Tests/PlumbDesignTests/MotionPolicyTests.swift (3 tests: reduce gives nil/crossfade, override beats everything, dsOverrides beat system).

## Not done
(must be empty to submit: finish it, or get the PM to descope it)

## Follow-ups
(ideas outside this ticket: the PM turns the good ones into tickets)

## Gotchas (for whoever touches this next)
- `MotionPolicy.override` is process-wide: always reset it to nil (use defer). PlumbShell and PlumbRender sites (fp-55k) should use `@Environment(\.motionPolicy)` or `MotionPolicy.current`.

## Needs (files outside my scope, questions)

## How to verify
- a1: swift test --package-path clients/apple/packages/PlumbKit --build-system swiftbuild --filter MotionPolicy (3 tests pass).
- a2: grep -rn 'accessibilityDisplayShouldReduceMotion\|accessibilityReduceMotion' clients/apple/packages/PlumbKit/Sources/PlumbDesign | grep -v MotionPolicy.swift prints nothing.

## Progress log
- 2026-11-28T07:35Z started
- 2026-11-28T07:39Z MotionPolicy added, PlumbDesign migrated, tests pass
- 2026-11-28T07:40Z asked @pm: fp-55j a2 cannot pass on macOS: BSD wc -l pads the count (' 0') so 'grep -qx 0' never matches, though the grep finds 0 files; please change the check to '... | wc -l | tr -d " " | grep -qx 0' (or use grep -c / test). Work is done and a1 passes.
