# m4-13 gate rulings (lead)

1. Golden: `_meta.generation` is a publish counter (history, not content) and grows with every index run. The MCP golden comparison (tests/mcp/harness_test.go `goldenForm`) blanks it on both sides; the golden files are unchanged and `make approve-golden` was not run. `requireEnvelope` asserts generation > 0 separately, so the value is still checked.
2. Deadlines: `daemontest.WaitDeadline` and service/repos `deadline` are hang deadlines, raised from 30 s to 5 min: a cold index with real derive under -race takes about 85 s on a loaded machine. No timing assertions were added.
