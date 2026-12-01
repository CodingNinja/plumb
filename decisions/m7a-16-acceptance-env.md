# m7a-16: how the fresh-clone acceptance was run

Context: the plan's last command must pass in a fresh clone. Decision: run `make fixtures` first (generated, gitignored) and run `make test` without PLUMB_REQUIRE_FIXTURES, while keeping it set for test-shell. Why: with it set globally, ReaderDemoIntegration fails in test-apple-pkg (no PLUMB_DEMO_PLUMBD there by design; make test-reader-demo covers it). Revisit if: test-apple-pkg starts exporting the daemon variable.
