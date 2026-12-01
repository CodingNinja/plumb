### m0-makefile-no-global-entitlements · 2026-11-13 · M0 · No global CODE_SIGN_ENTITLEMENTS on the xcodebuild command line
Context: §8.8 and BUILD_PROMPT §5 pass `CODE_SIGN_ENTITLEMENTS=Config/Plumb-Debug.entitlements` to xcodebuild.
Decision: The Makefile does not pass it. `project.yml` sets it per configuration on the Plumb target only.
Why: A command-line build setting applies to every target, including each SwiftPM package target, and the build failed with 'Build input file cannot be found' for Config/Plumb-Debug.entitlements inside every package.
Revisit if: Xcode scopes command-line overrides to one target.
