# pf-04: Today/Repository rows read findings in a batch

Before: one findings query (plus one evidence query) per attention item (todayItem -> Findings.Finding).
After: one batched query per 400 findings plus one evidence query per page (FindingsByFingerprint). Same records, same numbers out.
Not measured with the read bench (PO 2026-11-30: build-only check for the demo). Measure later with pf-02.
