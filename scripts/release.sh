#!/usr/bin/env bash
# Release pipeline (M12). `--check` is the dry run used by `make release-check`.
echo "release: not available before M12 (profile check, archive, export, DMG, notarytool, appcast, cask)"
exit 1
