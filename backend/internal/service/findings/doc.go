// Package findings serves Findings and Today from the engines' output: findings.list, findings.get and
// findings.setState, today.get, today.list and today.ack, documents.overlays (finding pins, through
// kit.OverlayProvider) and the today topic (APP_DESIGN 4.5.3, 4.5.15, 9.4, 10.12).
//
// Everything is read through the stores the engines write: the FindingReader that kit.As finds on the repository's
// index handle (findings, evidence, suppression matches, fingerprint aliases, attention items) and the ledger
// snapshot that kit.As finds on the runtime's ledger (the judgments). A finding's displayed state is the ledger's
// newest human or companion state over the engine's default (the findings_effective view of 9.4), reopened when the
// evidence changed; agent rows are only "Agent says". Rule ids, categories and kinds are strings from M4's rule
// catalogue: an id the catalogue does not know is shown as its id string (S54). Nothing switches over rule ids.
//
// The writes (findings.setState, today.ack) are human-only, go through the JudgmentStore and then ask the repository
// to refresh its L2 output (judge.L2Refresher), which M4's derive L2 run answers; the topic follows the index feed's
// findings and attention rows that run writes. The package also contributes a kit.SummaryCounter (the finding and
// needs-you counts of repos.summary and repos.list) and a kit.OverlayProvider (finding pins).
package findings
