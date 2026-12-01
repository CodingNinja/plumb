### m3a-06-inline-math · 2026-11-25 · M3a · Conservative inline math rule
Context: APP_DESIGN §10.3 wants inline `$...$` math with conservative rules and never in code. Prose and shell snippets are full of dollar signs ("$5 and $10", `echo $HOME and $PATH`), so a loose rule would turn them into math.
Decision: `gmext.InlineMath` (an inline parser triggered by `$`) makes a `MathInline` node only when all of these hold:
1. The opening `$` is followed by a non-space, is not followed or preceded by another `$`, and is not escaped (`\$`).
2. The FIRST later unescaped `$` on the same line closes the span. It must be preceded by a non-space and must not be followed by a digit or another `$`. If it fails any test there is no math (the scan does not look for a later `$`).
3. The span never crosses a line end and never holds a backtick.
Examples: `$x^2$`, `$a+b$` are math; `$5 and $10` (closing `$` preceded by a space), `$ a$`, `$a $`, `$a$5`, `$$x$$` inline are not. Code spans and code blocks are consumed by goldmark before the `$` is seen, so nothing inside code is ever math.
Why: the first-closer rule is what makes "$5 and $10" and shell variables safe without a word list; stopping at the first closer (instead of searching on) avoids pairing a price with a distant `$`. The backtick rule keeps a `$` from straddling a code span.
Revisit if: authors report real formulas that miss (`$a $` style spacing, or a closing `$` before a digit, as in `$x$2`); then add an explicit escape or a per-document switch rather than loosening the default.
