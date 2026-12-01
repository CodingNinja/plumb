#!/bin/bash
# Builds plumbd into Plumb.app/Contents/Helpers and installs its LaunchAgent plist into
# Plumb.app/Contents/Library/LaunchAgents (AM1 §3, V58). Run by the Plumb target's "Build plumbd" phase, before
# Xcode signs the app, so the outer signature seals both files.
#
# Debug: the agent's label carries the worktree id and plumbd gets the worktree's own data directory, so two
# worktrees never share a daemon, a socket or ~/Library/Application Support/Plumb (APP_DESIGN §8.9), and the agent
# is associated with the Debug app's own bundle id (app.plumb.mac.dev, decisions/uit-01-debug-bundle-id.md).
# Release: the plist ships exactly as clients/apple/mac/Resources/LaunchAgents/app.plumb.plumbd.plist.
set -euo pipefail

: "${SRCROOT:?run from Xcode (SRCROOT unset)}"
: "${TARGET_BUILD_DIR:?run from Xcode (TARGET_BUILD_DIR unset)}"
: "${CONTENTS_FOLDER_PATH:?run from Xcode (CONTENTS_FOLDER_PATH unset)}"

plist_name="app.plumb.plumbd.plist"
contents="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH"
helpers="$contents/Helpers"
agents="$contents/Library/LaunchAgents"
work="${DERIVED_FILE_DIR:-$TARGET_TEMP_DIR}/plumbd"
mkdir -p "$helpers" "$agents" "$work"

# Xcode's PATH has no Homebrew; find the go the Makefile would use.
go_bin="$(PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin" command -v go || true)"
[ -n "$go_bin" ] || { echo "error: go not found (brew bundle --file Brewfile installs it)" >&2; exit 1; }

# The version the app expects in the handshake: MARKETING_VERSION+CURRENT_PROJECT_VERSION, the same string
# DaemonController builds from CFBundleShortVersionString and CFBundleVersion.
version="${MARKETING_VERSION:-0}+${CURRENT_PROJECT_VERSION:-0}"

# Hermetic like the Makefile's GO_ENV (decisions/m0b-01-hermetic-go-env.md): the system clang, none of the
# user's or Xcode's CGO_* flags, Xcode's SDK and deployment target for cgo.
slices=()
for arch in ${ARCHS:-arm64}; do
  case "$arch" in
    arm64) goarch=arm64 ;;
    x86_64) goarch=amd64 ;;
    *) echo "error: no Go architecture for $arch" >&2; exit 1 ;;
  esac
  out="$work/plumbd-$goarch"
  echo "+ go build -o $out ./cmd/plumbd (GOARCH=$goarch, version $version)"
  env -u CGO_CFLAGS -u CGO_CPPFLAGS -u CGO_CXXFLAGS -u CGO_LDFLAGS -u GOFLAGS \
    GOTOOLCHAIN=auto GOOS=darwin GOARCH="$goarch" CC=/usr/bin/clang CXX=/usr/bin/clang++ \
    MACOSX_DEPLOYMENT_TARGET="${MACOSX_DEPLOYMENT_TARGET:-26.0}" \
    "$go_bin" -C "$SRCROOT/../../backend" build -trimpath -ldflags "-X main.version=$version" -o "$out" ./cmd/plumbd
  slices+=("$out")
done
if [ "${#slices[@]}" -eq 1 ]; then
  cp -f "${slices[0]}" "$work/plumbd.new"
else
  lipo -create -output "$work/plumbd.new" "${slices[@]}"
fi

# Replace and re-sign the helper only when the build changed, so its file identity (inode) marks a new build
# (DaemonController restarts a daemon not running from the bundled file). Signing is not
# deterministic, so the comparison is against the last unsigned build.
if [ -f "$helpers/plumbd" ] && cmp -s "$work/plumbd.new" "$work/plumbd.built"; then
  rm -f "$work/plumbd.new"
else
  # A new file, never an overwrite: the kernel caches a binary's code signature per vnode, so rewriting a
  # signed helper in place makes launchd refuse it (Launch Constraint Violation). Sign a new file, then rename
  # it into place (decisions/m0b-08-helper-install.md).
  cp -f "$work/plumbd.new" "$helpers/.plumbd.tmp"
  # Nested code must be signed before Xcode signs the app. Same identity as the app; hardened runtime when
  # the app has it; no entitlements (plumbd never gets an entitlements file, APP_DESIGN §8.7).
  identity="${EXPANDED_CODE_SIGN_IDENTITY:-}"
  [ -n "$identity" ] || identity="-"
  sign_flags=(--force --sign "$identity" --identifier app.plumb.plumbd)
  if [ "${ENABLE_HARDENED_RUNTIME:-NO}" = "YES" ]; then
    sign_flags+=(--options runtime)
  fi
  if [ "${CONFIGURATION:-Debug}" = "Release" ]; then
    sign_flags+=(--timestamp)
  else
    sign_flags+=(--timestamp=none)
  fi
  codesign "${sign_flags[@]}" "$helpers/.plumbd.tmp"
  mv -f "$helpers/.plumbd.tmp" "$helpers/plumbd"
  mv -f "$work/plumbd.new" "$work/plumbd.built"
fi

src="$SRCROOT/mac/Resources/LaunchAgents/$plist_name"
dst="$work/$plist_name"
cp -f "$src" "$dst"
if [ "${CONFIGURATION:-Debug}" != "Release" ]; then
  top="$(git -C "$SRCROOT" rev-parse --show-toplevel)"
  wt_id="${WT_ID:-$(printf '%s' "$top" | shasum | cut -c1-8)}"
  data_dir="${PLUMB_DATA_DIR:-$top/.build/plumb-data}"
  mkdir -p "$data_dir"
  /usr/libexec/PlistBuddy \
    -c "Set :Label app.plumb.plumbd.$wt_id" \
    -c "Add :ProgramArguments: string -data" \
    -c "Add :ProgramArguments: string $data_dir" \
    -c "Add :StandardErrorPath string $data_dir/plumbd.log" \
    -c "Set :AssociatedBundleIdentifiers:0 ${PRODUCT_BUNDLE_IDENTIFIER:-app.plumb.mac.dev}" \
    "$dst" > /dev/null
fi
plutil -lint -s "$dst"
if ! cmp -s "$dst" "$agents/$plist_name"; then
  cp -f "$dst" "$agents/$plist_name"
fi
