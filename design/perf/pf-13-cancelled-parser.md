# pf-13: a cancelled tree-sitter parse is never reused

**Symptom.** plumbd aborted (SIGABRT, `Assertion failed: (self->finished_tree.ptr), function ts_parser_parse,
parser.c:2197`) under load, right after `content.parse: adapter over its hang guard` warnings. The app lost
plumbd.

**Cause.** go-tree-sitter v0.25.0's C parser checks the cancellation flag during the final balancing step
(`ts_parser__balance_subtree`). Cancelled there, it sets `canceled_balancing` and returns no tree.
`ts_parser_reset` frees the finished tree but leaves `canceled_balancing` set. Our pool reset the parser and handed
it out again, so the next parse jumped straight to the balancing step with no tree and hit the assertion.
Balancing is about the last 1% of a parse, so only cancellations under load (hang guard, context ends) ever hit it.

**Fix.** `pooledParser.parse` marks the parser *spent* whenever a parse ends without a tree or the cancellation
fired. `parserPool.put` closes spent parsers instead of returning them to the pool. A new parser costs microseconds,
and cancellations are rare, so this costs nothing measurable. We keep the cancellation flag: the progress-callback
API leaks one handle per parse (decisions/m3a-09-c-memory.md).

**Test.** `TestCancelledParsesUnderLoad` (backend/internal/source/treesitter/pool_test.go) runs 2×GOMAXPROCS
goroutines that time a full parse, then cancel the next one in the last 30% of its run, where balancing runs (64 KB file, 15 rounds, ~8 s). Before
the fix it aborted the test process within 1-2 s on every run (4 of 4); after the fix it passes.
