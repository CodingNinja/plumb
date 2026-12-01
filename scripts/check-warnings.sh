#!/usr/bin/env bash
# Zero warnings in OUR code: any `warning:` in .build/logs/*.log that points under clients/ (including clients/apple/packages/PlumbKit/Sources and
# PlumbClient/Sources and PlumbShell/Sources), backend/, tools/ or evals/ fails. Warnings inside third-party checkouts are reported but never fail (BUILD_PROMPT §5).
cd "$(dirname "$0")/.."
shopt -s nullglob
logs=(.build/logs/*.log)
[ ${#logs[@]} -eq 0 ] && { echo "check-warnings: no logs in .build/logs (run a build first)"; exit 0; }
ours="$(grep -hE 'warning:' "${logs[@]}" | grep -E "/(clients|backend|evals|tools)/" | grep -vE '\.build/|SourcePackages/|checkouts/' | sort -u)"
third="$(grep -hE 'warning:' "${logs[@]}" | grep -E '\.build/|SourcePackages/|checkouts/' | sort -u | wc -l | tr -d ' ')"
[ "$third" != "0" ] && echo "check-warnings: $third third-party warning line(s) ignored"
if [ -n "$ours" ]; then echo "warnings in our code:"; echo "$ours" | head -40; exit 1; fi
echo "check-warnings: ok"
