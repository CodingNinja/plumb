// Package watch turns operating-system file notifications into batches of file-level events (AM1 §4.2, APP_DESIGN
// §10.1). One Backend per OS sits behind the same interface: FSEvents through cgo on macOS, inotify on Linux and
// ReadDirectoryChangesW on Windows. Everything above it (the ignore prefilter, storm mode, the reconcile planner) is
// portable code that only sees Event and Flags.
//
// The event-translation functions of every backend are pure and build on every OS, so their unit tests run
// everywhere; only the code that makes system calls is behind a build tag.
package watch
