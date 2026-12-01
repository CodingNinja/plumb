// Package world is the demo world: a small, protocol-independent Go model of what a Plumb user would see in the
// demo (repositories with designed UI states, documents, links, history, findings, claims, agent sessions,
// scopes, judgments, Today items and notifications).
//
// The world is a fixture, not an engine. Every synthetic value (freshness score, authority label, claim status)
// is chosen deterministically from the planted scenarios of the Entropy telltale fixture and simple rules, and
// carries the basis and reason a real engine would state. The world never depends on the plumb.v1 protocol
// types: the demo server (m6a-04, m6a-05) maps these structs to protocol results.
//
// The committed files live in fixtures-demo/ and are produced by cmd/derive-world. The model is read with Load.
package world
