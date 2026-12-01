# m6b-07: DesignLint rule details

Context: APP_DESIGN §5.12 leaves some edges open.

Decision:
- Zero passes the spacing gate (`.padding(0)`, `spacing: 0` mean no spacing, not an off-grid value). Everything else must be in {2, 4, 6, 8, 12, 16, 20, 24, 32, 48}; arithmetic on a DS.Space value (`DS.Space.m * 3`) is checked on its literals.
- Spacing and dash gates and literal colour/font/duration gates do not apply inside PlumbDesign (where the tokens are defined); `.repeatForever`, `.bounce` and durations over 0.6 s apply everywhere.
- Glass is allowed only under `Features/<area>/Chrome/` and `PlumbDesign/Glass/`; PlumbRender and `Features/*/Content/` never, and never inside a `ScrollView`/`List` call's arguments or closure. `.glassProminent` is allowed only under `PlumbDesign/Glass/`.
- Any argument labelled `duration:` with a numeric literal is a literal duration (also non-animation APIs); use a named token.
- `designlint` with no arguments scans clients/apple/{mac,ios}/Sources and clients/apple/packages/*/Sources, skipping Tests, Generated and .build; with arguments (Makefile lint-shell) it scans those roots.
- lint-tokens.sh keeps only concatenated strings and ALL-CAPS; its colour grep moved to DesignLint.

Why: keeps false positives at zero on the current tree while covering every row of the gate table.

Revisit if: a real non-animation `duration:` argument is needed (add an allow rule), or a screen needs zero-valued spacing flagged.
