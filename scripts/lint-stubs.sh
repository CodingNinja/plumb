#!/usr/bin/env bash
# No placeholders in shipped code. SCAFFOLD(Mn) markers are allowed until clients/apple/Config/CurrentMilestone reaches Mn;
# from M12 any SCAFFOLD fails (BUILD_PROMPT §5).
cd "$(dirname "$0")/.."
fail=0
# Test fixtures and tests carry TODO/FIXME as data, and the code-comments adapter's detector names them in its regex.
excl=(--exclude-dir=testdata --exclude='*_test.go')
dirs=(clients/apple/mac clients/apple/ios clients/apple/uitests clients/apple/packages/PlumbKit/Sources clients/apple/packages/PlumbClient/Sources clients/apple/packages/PlumbShell/Sources backend)
hits="$(grep -rnE --include='*.swift' --include='*.go' "${excl[@]}" '\b(TODO|FIXME|XXX)\b|fatalError\("not implemented"\)|"Lorem|"Coming soon|"Placeholder' "${dirs[@]}" 2>/dev/null | grep -v '^backend/internal/adapters/codecomments/codecomments.go:')"
if [ -n "$hits" ]; then echo "placeholders:"; echo "$hits"; fail=1; fi
order="M0 M1 M2 M3 M4 M5 M6 M7a M7b M7c M8 M9 M10 M11 M12 M13 M14"
rank() { local i=0; for m in $order; do [ "$m" = "$1" ] && { echo $i; return; }; i=$((i+1)); done; echo -1; }
current="$(tr -d '[:space:]' < clients/apple/Config/CurrentMilestone)"
cur_rank="$(rank "$current")"
[ "$cur_rank" -lt 0 ] && { echo "clients/apple/Config/CurrentMilestone has an unknown milestone: $current"; exit 1; }
while IFS= read -r line; do
  [ -z "$line" ] && continue
  m="$(printf '%s' "$line" | sed -E 's/.*SCAFFOLD\((M[0-9]+[abc]?)\).*/\1/')"
  r="$(rank "$m")"
  if [ "$r" -lt 0 ]; then echo "SCAFFOLD with unknown milestone: $line"; fail=1
  elif [ "$cur_rank" -ge "$r" ] || [ "$cur_rank" -ge "$(rank M12)" ]; then echo "SCAFFOLD(${m}) is overdue at $current: $line"; fail=1; fi
done < <(grep -rnE --include='*.swift' --include='*.go' "${excl[@]}" 'SCAFFOLD\(' "${dirs[@]}" 2>/dev/null)
[ $fail -eq 0 ] && echo "lint-stubs: ok"
exit $fail
