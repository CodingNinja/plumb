#!/usr/bin/env bash
# M1 wiring check (BUILD_PROMPT §6 M1): `make fixtures` run twice from a cold cache prints identical tree hashes and
# produces identical `git log --all --format=raw` for every repository; a third run that hits the cache agrees too;
# small generates cold in 5 s or less. Run through `make fixtures-check`.
set -euo pipefail
cd "$(dirname "$0")/.."

work="$(mktemp -d "${TMPDIR:-/tmp}/fixtures-check.XXXXXX")"
trap 'rm -rf "$work"' EXIT

# Prints "<relative repo path>" then the raw log of every repository under a fixture folder, sorted by path.
raw_logs() {
  local root="$1" dir rel
  while IFS= read -r dir; do
    rel="${dir#"$root"/}"
    echo "=== $rel"
    git -c safe.directory='*' -C "$dir" log --all --format=raw
  done < <(find "$root" -name .git -prune -o -type d \( -exec test -e '{}/.git' \; -o -exec test -f '{}/HEAD' -a -d '{}/objects' \; \) -print -prune 2>/dev/null | sort)
}

snapshot() {
  local label="$1" profile
  make fixtures > "$work/$label.make.log" 2>&1 || { tail -n 40 "$work/$label.make.log"; echo "fixtures-check: make fixtures failed ($label)"; exit 1; }
  grep -E '^[0-9a-f]{64}  fixtures/entropy-' "$work/$label.make.log" | sort > "$work/$label.hashes"
  [ "$(wc -l < "$work/$label.hashes")" -eq 5 ] || { echo "fixtures-check: expected 5 hashes, got $(wc -l < "$work/$label.hashes") ($label)"; exit 1; }
  for profile in small edge refusals injection secrets; do
    raw_logs "fixtures/entropy-$profile" > "$work/$label.$profile.log"
  done
}

compare() {
  local a="$1" b="$2" profile status=0
  diff "$work/$a.hashes" "$work/$b.hashes" > /dev/null || { echo "fixtures-check: hashes differ ($a vs $b)"; diff "$work/$a.hashes" "$work/$b.hashes" || true; status=1; }
  for profile in small edge refusals injection secrets; do
    cmp -s "$work/$a.$profile.log" "$work/$b.$profile.log" || { echo "fixtures-check: git log differs for $profile ($a vs $b)"; status=1; }
  done
  return $status
}

rm -rf fixtures/.cache
snapshot first
rm -rf fixtures/.cache
snapshot second
compare first second
snapshot cached
compare first cached

# Cold time of small (the generator run only; the build is already done by make fixtures). The best of three cold
# runs counts, so a machine busy with other work does not fail the budget; every run is cold (--no-cache).
best=""
for attempt in 1 2 3; do
  timing="$(swift run --skip-build --package-path tools/entropy entropy --seed 42 --profile small --out "$work/small-timing" --no-cache --timing 2>&1 >/dev/null | grep -E '^entropy: small ')"
  seconds="$(echo "$timing" | sed -E 's/^entropy: small ([0-9.]+) s.*/\1/')"
  echo "small cold generation, run $attempt: ${seconds} s"
  if [ -z "$best" ] || awk -v s="$seconds" -v b="$best" 'BEGIN { exit !(s < b) }'; then best="$seconds"; fi
  awk -v s="$best" 'BEGIN { exit !(s <= 5.0) }' && break
done
echo "small cold generation: ${best} s (budget 5 s)"
awk -v s="$best" 'BEGIN { exit !(s <= 5.0) }' || { echo "fixtures-check: small took more than 5 s"; exit 1; }

cat "$work/first.hashes"
echo "fixtures-check: ok (two cold runs and a cache hit agree on every hash and git log)"
