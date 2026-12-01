#!/usr/bin/env bash
# Prints the one public domain (config/public-site.json, decisions/0007) for `make gen` to hand to xcodegen.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
domain="$(jq -er '.domain' "$root/config/public-site.json")"
[ -n "$domain" ] || { echo "error: config/public-site.json has an empty domain" >&2; exit 1; }
printf '%s\n' "$domain"
