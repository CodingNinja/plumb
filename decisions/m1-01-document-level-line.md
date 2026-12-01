### m1-01-document-level-line · 2026-11-13 · M1 · Document-level findings use line 0
Context: §15.4's expectations schema requires `line` on every finding, but some findings (orphans, islands, doc bursts, plan completed) are about a whole document and have no line.
Decision: `LineTarget.document` records `line: 0` and no needle. Every other line is resolved after assembly from a needle that must occur on exactly one line of the file in its snapshot (0 or 2+ matches fail the run).
Why: Keeps all seven fields present (m1-09 audits that) without inventing a line, and 0 can never collide with a real 1-based line.
Revisit if: the M2/M4 engines report document-level findings with another line convention; change the encoding here and in the engine tests together.
