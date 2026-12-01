// Package testsupport holds the helpers backend tests use to find the generated
// fixtures, copy them into disposable sandboxes and run git for test SETUP.
//
// It is a test-only package: import it from _test.go files and backend/tests,
// never from production code. Every write happens under t.TempDir(); the
// fixtures themselves are never modified, and ScratchGit is never used by Plumb.
package testsupport
