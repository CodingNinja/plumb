// Package locator finds a registered repository again after it moves (spec §8.5, §10.1, AM1 §3).
//
// Create reads the platform identity of a directory and returns a repo.Locator to store next to the path.
// Resolve takes that Locator and the stored path back and says whether the repository is still there (ok), has
// moved (moved, with the new path), or cannot be found (missing).
//
// What each platform can do:
//
//   - macOS with cgo: a bookmark made through the CoreFoundation C API. A moved folder is found again.
//   - everywhere else (Linux, Windows, macOS built without cgo): a file id, (st_dev, st_ino) or the Windows
//     volume serial plus the 128-bit file id. An id cannot be turned back into a path, so Resolve only checks that
//     the stored path still names the same directory: ok, or missing. The registry keeps the row and the UI asks
//     the user where the folder went.
//   - path_only is the last resort when no identity can be read.
//
// Both functions only read the file system. Neither opens a file's content or touches a git directory.
package locator
