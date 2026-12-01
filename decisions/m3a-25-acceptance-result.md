# m3a-25: M3a acceptance result

Context: fresh `git clone` of master at ab7862d into an empty temp dir, `make fixtures` first, then each plan acceptance check.

Decision: M3a is accepted. All checks passed (Apple M1 Max, 2026-11-25).

Why: see the handoff handoffs/m3a-25.md for each command and key output.

Revisit if: a later task changes the 148-doc count or the fixtures hash lines.

Benchmarks (go test -bench . -benchmem -count=3, 5,000-line synthetic doc):
- parse BenchmarkParse5kLines: 27.9 / 32.9 / 34.8 ms/op (2.3-2.9 MB/s), ~17 MB/op, ~70.7k allocs/op.
- render BenchmarkBuild5kLines: 9.6 / 10.5 / 10.4 ms/op (6.7-7.3 MB/s), ~5.3 MB/op, ~50.4k allocs/op.
