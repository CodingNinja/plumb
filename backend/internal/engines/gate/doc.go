// Package gate is the pure documentation quality gate (APP_DESIGN §10.11, rule agent.source_without_docs@1).
//
// Given the changed source files S, the changed docs D, the docs impacted by S and whether the change is
// acknowledged, Evaluate answers warn, info or pass and names the impacted docs with the source files that implicate
// them. The package reads nothing: no git, no index, no clock. internal/indexer/query builds the input. The gate is a
// request for an explicit decision and never a failure by default.
package gate
