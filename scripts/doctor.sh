#!/usr/bin/env bash
# make doctor: explains what is missing. Fails only on hard requirements; Xcode 26.x and missing signing only warn.
cd "$(dirname "$0")/.."
. scripts/_wt.sh
fail=0
ok()   { printf '  ok    %s\n' "$*"; }
warn() { printf '  warn  %s\n' "$*"; }
bad()  { printf '  FAIL  %s\n' "$*"; fail=1; }
vge()  { [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -1)" = "$1" ]; }  # $1 <= $2

xc="$(xcodebuild -version 2>/dev/null | awk '/^Xcode/{print $2}')"
if [ -z "$xc" ]; then bad "Xcode not found (xcode-select -p: $(xcode-select -p 2>&1))"
elif vge 27 "$xc"; then ok "Xcode $xc"
else warn "Xcode $xc (27 wanted; builds on 26.x are fine, App Store upload needs 27: recorded under Waiting on a human)"; fi

macos="$(sw_vers -productVersion)"; vge 26 "$macos" && ok "macOS $macos" || bad "macOS $macos (26 or newer required)"

gv="$(git --version | awk '{print $3}')"
if vge 2.45 "$gv"; then ok "git $gv"
elif vge 2.36 "$gv"; then warn "git $gv (2.45+ recommended for GIT_NO_LAZY_FETCH; Plumb probes the behaviour at discovery)"
else bad "git $gv (2.36 required)"; fi

if command -v go >/dev/null; then ok "$(go version) (any version works: backend/go.mod's toolchain line fetches the pinned one)"
else bad "go missing: run 'brew bundle --file Brewfile'"; fi

for tool in xcodegen xcbeautify swiftformat; do
  if command -v "$tool" >/dev/null; then ok "$tool $($tool --version 2>&1 | head -1)"; else bad "$tool missing: run 'brew bundle --file Brewfile'"; fi
done

for kind in iphone ipad; do
  if id="$(scripts/sim-id.sh $kind 2>/dev/null)"; then ok "simulator ($kind): $id"; else bad "no usable $kind simulator (xcrun simctl list runtimes)"; fi
done

if [ -f clients/apple/Config/Signing.local.xcconfig ]; then ok "clients/apple/Config/Signing.local.xcconfig present"
else warn "clients/apple/Config/Signing.local.xcconfig missing. Create it with 'DEVELOPMENT_TEAM = <your team id>' (and optionally 'PLUMB_DEV_CLOUD = 1'); without it Debug builds are ad-hoc signed and the companion builds unsigned"; fi

if xcrun --find FoundationModels >/dev/null 2>&1 || [ -d "$(xcrun --show-sdk-path)/System/Library/Frameworks/FoundationModels.framework" ]; then
  ok "FoundationModels framework present in the SDK (Apple Intelligence availability is checked at runtime; info only)"
else warn "FoundationModels framework not in the SDK (info only)"; fi

for link in plumb plumb-hook; do  # dev symlinks to a locally built Go binary, if any
  p="$HOME/.local/bin/$link"
  if [ -L "$p" ]; then [ -e "$p" ] && ok "$p -> $(readlink "$p")" || warn "$p is a dangling symlink"; fi
done

if automationmodetool 2>&1 | grep -qi "enabled"; then ok "UI-test automation mode enabled"
else warn "UI-test automation mode not confirmed; the first 'make ui' may wait for an authorisation prompt (V46: run 'sudo automationmodetool enable-automationmode-without-authentication' once)"; fi

echo "worktree id: $WT_ID"
exit $fail
