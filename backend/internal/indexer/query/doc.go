// Package query holds the on-demand APIs that agents and the CLI call: the prior check, impact and simulation, the
// quality gate, change reports, capsules, and refutation and refusal analysis. They are not DAG engines: each call
// reads the stored snapshot and answers one question. M8 wires them to MCP and the CLI; M5 adds no protocol op.
//
// Layout (decisions/m5-01-package-layout.md): query.go (this task) holds Deps, Service and New; every API lives in
// its own file prefix, owned by one task: prior* (m5-20), impact* (m5-21), gate* (m5-22), changes* (m5-23),
// refute* (m5-08), refusal* (m5-10), capsule* (m5-27). An API is a method on *Service, so no shared list needs
// editing. Every list result is bounded (S10): it takes a limit, applies DefaultLimit when the limit is zero and
// never returns more than MaxLimit.
package query
