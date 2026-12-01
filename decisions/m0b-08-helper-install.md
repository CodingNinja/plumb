# m0b-08: how plumbd gets into Plumb.app

**Context.** AM1 §3 puts `plumbd` in `Plumb.app/Contents/Helpers` and registers it with `SMAppService.agent(plistName:)`. That API reads the plist from `Contents/Library/LaunchAgents`. Xcode signs the app after all build phases run, and every nested binary must already be signed by then.

**Decision.**
- A post-compile Run Script phase on the Plumb target ("Build plumbd", `Scripts/build-plumbd.sh`, always runs) does the build:
  - It runs `go build -trimpath -ldflags "-X main.version=$MARKETING_VERSION+$CURRENT_PROJECT_VERSION"` once per arch in `$ARCHS` and joins the results with `lipo`.
  - The Go environment is the Makefile's hermetic one: system clang, no CGO_* flags. Go is found on Homebrew paths, because Xcode's PATH has none.
- The script copies the result into Contents/Helpers only when the unsigned build changed. It signs a temporary file with the app's identity (`--identifier app.plumb.plumbd`, hardened runtime when the app has it, no entitlements, a timestamp in Release only), then renames it into place.
- The plist source lives in `Apps/Mac/Resources/LaunchAgents/` and is excluded from the Resources build phase. The script lints it and copies it to `Contents/Library/LaunchAgents/`.

**Why.**
- Copying only on change keeps the helper's file identity meaningful: renaming a new file into place gives it a new inode, and DaemonController restarts a daemon whose executable is a different file than the bundled helper.
- Signing and renaming means a signed binary is never rewritten in place. The kernel caches signatures per vnode, so this is defensive. It did not turn out to be the cause of the Launch Constraint Violation in V58.
- The version string matches the app's CFBundleShortVersionString+CFBundleVersion, so the handshake check (M7) can compare them directly.

**Revisit if** the Go build moves into the Makefile (prebuilt artefact), or Release needs a universal build tested on x86_64 (only arm64 was built here).
