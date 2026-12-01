// Package service is what plumbd -mode standalone serves (MP plan, decisions/mp-01-layout.md): the real-mode op set,
// built from the contributions each area registers.
//
// Each area task adds one register_<area>.go file whose init() calls Register with the constructors of its
// contributions (ops, topics, providers; pack "core", S51). Build makes a kit.Catalogue of all of them for a daemon
// runtime, refusing duplicates, and SessionConfig binds its ops and topics into a session.Config. An op nobody
// registered stays unbound: it is not in session.welcome ops[] and answers method-not-found, never fake success.
package service
