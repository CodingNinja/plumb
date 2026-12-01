# m3b-19: the .gitattributes matcher and its supported subset

## Context
`is_generated` must also come from `.gitattributes` `linguist-generated` (§10.17). The files are read from the snapshot tree through `repo.Source.ReadBlob` (S27), never from the disk.

## Decision
Every `.gitattributes` blob of the snapshot (clean, present, any directory depth) is parsed by `backend/internal/indexer/content/gitattributes.go`. Supported:
- Lines `pattern attr...`; blank lines and `#` comments are skipped.
- The attribute forms `linguist-generated`, `linguist-generated=true` (set), `-linguist-generated`, `linguist-generated=false` (unset), `!linguist-generated` (back to unspecified). Other values (`=maybe`) and other attributes are ignored. Within one line the last mention wins.
- Patterns: `*` and `?` (never cross `/`), `[set]` with ranges and `!`/`^` negation, backslash escapes, `**` as a whole segment (zero or more directories; a trailing `**` needs at least one segment). A pattern with no `/` matches the base name at any depth below the file's directory; a pattern with a `/` (a leading one is removed) is anchored at the directory of its `.gitattributes`.
- Precedence: files are applied shallowest first, so a deeper file wins; later lines win within a file. A file applies only to paths below its directory.

Not supported, and skipped (the line is ignored, never an error): macro lines `[attr]`, quoted patterns, patterns ending in `/` (git itself ignores those), `$GIT_DIR/info/attributes` and the global attributes file, `core.attributesFile`, case-insensitive matching (`core.ignorecase`), uncommitted (worktree-modified) `.gitattributes` files.

## Why
This is the subset repositories use for generated trees; it is the git rules for the one attribute without calling git per path (3,000 paths).

## Revisit if
A real repository relies on a macro or quoted pattern for linguist-generated, or on `info/attributes`.
