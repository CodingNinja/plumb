// Package shell is the demo shell area: repos, scopes, the sidebar summary, Today, findings, judgments and the
// live topics (repos, repos.summary, index.progress, today, agents.activity, notifications), served from the demo
// world (M6a, seams S9 S10 S14 S20 S21 S49). It implements gen.ShellHandlers over the world plus the area's own
// mutable state, and moves on the demo timer (host.Animator). Judgments go through host.Judgments so that undo
// restores them and so that the reader area's verify and refute undo through the same judgments.undo.
//
// Nothing here reads the wall clock: time is host.Clock (S14).
package shell
