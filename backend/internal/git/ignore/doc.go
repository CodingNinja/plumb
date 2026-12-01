// Package ignore is a small, pure gitignore matcher for folders that are not git repositories (§10.2: "Plain folders
// use a gitignore matcher, tested against git on a fixture corpus"). Inside a git repository git itself is the oracle
// (git check-ignore); this package answers the same question without git.
//
// What it implements, per gitignore(5): .gitignore files at any depth (and .plumbignore, same syntax, evaluated after
// the .gitignore of the same directory so it wins), comments, escaped leading # and !, trailing-space trimming,
// negation, anchoring by a slash, directory-only patterns, wildcards * ? [...] (with [:class:] and ranges), and **
// (leading, trailing and middle). Last match wins within a file, deeper files win over shallower ones, and a path
// below an ignored directory is ignored whatever a negation says (git cannot re-include it either).
//
// What it deliberately leaves out: $GIT_DIR/info/exclude and core.excludesFile (a plain folder has no git dir and
// Plumb never reads the user's git config), and symlinked ignore files (git refuses them too).
//
// On top of git's rules it applies the always-ignored list of §10.2 (AlwaysIgnored) unless Options.NoBuiltin is set;
// the tests against git set it, because git does not know that list. SkipContent holds the content rules of the same
// list (size, binary, LFS pointer) for callers that read bytes.
//
// The matcher reads only through an fs.FS (callers pass os.Root.FS(), so no path escapes the folder), never writes,
// and is safe for concurrent use.
package ignore
