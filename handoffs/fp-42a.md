# fp-42a: repos.briefing (daemon)
Done: service/briefing (Assemble + op, registered in service/register_briefing.go). Reads the stored deterministic
briefing, snapshot documents, files (read time) and decisions (counts by source). States: scanning (with docs_found),
ready, partial (unusual names / no briefing yet), empty. `DefaultChooser` (Chooser interface) returns nil: fp-42b fills it.
Not done: `purpose` (no source sentence in the stored briefing), AI lines. No tests (PO: finish today).
