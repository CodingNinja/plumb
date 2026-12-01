#!/usr/bin/env bash
# Token lint: the text checks DesignLint (tools/designlint, SwiftSyntax) does not cover. Literal colours, font sizes,
# durations, spacing, glass, dashes and motion are DesignLint's (APP_DESIGN §5.12). Here: concatenated UI strings
# and ALL-CAPS styling outside PlumbDesign (§8.10).
cd "$(dirname "$0")/.."
fail=0
dirs=(clients/apple/mac/Sources clients/apple/ios/Sources clients/apple/packages/*/Sources clients/apple/uitests)
excl=(--exclude-dir=PlumbDesign --exclude-dir=.build --exclude-dir=Generated)
hits="$(grep -rnE --include='*.swift' "${excl[@]}" '(Text|Label|Button|Toggle|Section|navigationTitle)\(("[^"]*"[[:space:]]*\+|[A-Za-z_][A-Za-z0-9_.]*[[:space:]]*\+[[:space:]]*")' "${dirs[@]}" 2>/dev/null)"
if [ -n "$hits" ]; then echo "concatenated UI strings (use typed LocalizedStringResource arguments):"; echo "$hits"; fail=1; fi
hits="$(grep -rnE --include='*.swift' "${excl[@]}" '\.(uppercased|capitalized)\(\)|\.textCase\(\.uppercase\)' "${dirs[@]}" 2>/dev/null)"
hits="$(printf '%s\n' "$hits" | grep -vE '\.prefix\(1\)\.uppercased\(\) \+ [A-Za-z_.()", :]*\.dropFirst\(\)' | grep -v '^$')"
if [ -n "$hits" ]; then echo "ALL-CAPS styling is not allowed:"; echo "$hits"; fail=1; fi
[ $fail -eq 0 ] && echo "lint-tokens: ok"
exit $fail
