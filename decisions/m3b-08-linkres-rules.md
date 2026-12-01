# m3b-08: link resolution rules the spec leaves open

## Context
APP_DESIGN §10.5 gives the order of checks; several edges are not spelled out. The engine is
`backend/internal/engines/linkres` (pure; an `Oracle` interface the links pass implements in memory).

## Decision
- **outside_repo test:** for a non-external, non-wikilink, non-mention link, `TargetPath` is `".."` or starts with
  `"../"` (parse.OutsideRepo), or `TargetPath == ""` and `TargetAnchor == ""` (the adapter kept nothing). An empty path
  with an anchor is a same-document fragment: it resolves against `FromDocPath`.
- **Case-only rename suppression:** when the exact path is not in the tree, a case-insensitive hit exists, and
  `DefaultTreeHasExact(path)`, the result is `ok` (TargetPath = the link's path), not a fall-through to missing_file.
  `CaseFold` hits equal to the path itself are ignored; candidates are sorted, `TargetPath` = first.
- **Anchors:** exact match, else case-insensitive (GitHub scrolls to headings ignoring case). A target with no anchor set
  (source file, `#L10`) accepts any anchor. Anchors are not checked for ok_not_checked_out targets (not readable).
- **Symbols:** match the full name (trailing `(...)` stripped), then the last segment after `.`, `::` or `#`.
  Several keys: `ok` with the smallest key as TargetSymbolKey and all keys in Candidates (no `ambiguous`: §10.5 says ok or
  missing_symbol).
- **Path mentions:** suffix match on component boundaries via the oracle; an exact full-path hit beats longer-path
  siblings; several remaining: `ambiguous`, sorted candidates; none: `missing_file` with `RenamedTo` from lineage.
- **Wikilinks:** the page name is `Destination` (TargetPath is empty from the adapter), a trailing `.md` dropped; the
  anchor check and sparse rule apply to the unique match.
- **Commands:** only package managers (npm/pnpm/yarn/bun), make, just and `./path` are checkable; other tools are ok.
  A package manager different from a known `PackageManager` is missing; `<pm> run X` / unknown subcommand X must be in
  Scripts; known built-ins (install, test, ...) need none. make: every non-flag, non-`VAR=x` word must be a target; just:
  the first word. `-C/-f/--directory/--file` makes the command unverifiable, so ok. `&&`, `||`, `;`, `|` split segments.
- TargetPath is never re-normalised; `external_ok`/`external_broken` are never produced here.

## Why
Precision over recall (P7): anything the facts cannot speak for is not flagged.

## Revisit if
Eval shows false missing_command for npm built-ins not in the list, or users want symbol ambiguity surfaced.
