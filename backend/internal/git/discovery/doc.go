// Package discovery finds the git binary and the editor CLIs (§10.2), probes whether GIT_NO_LAZY_FETCH is honoured
// (V31), and reads the git facts of a repository (§9.2). Discovery runs once at onboarding or when the git setting
// changes, never on the launch path; launch only calls Revalidate (a stat and `git --version`).
package discovery
