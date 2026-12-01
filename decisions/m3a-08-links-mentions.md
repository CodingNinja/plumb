# m3a-08: how links and mentions are recorded

## Context
APP_DESIGN §10.3 and §9.1 list the link kinds and columns; `doc.Link` has no field for "outside the repo", for the footnote kind, or for a wikilink's heading, and resolution against a snapshot is M3b's.

## Decisions
- **Kinds.** `[x](d)` is `inline` when the destination is written inside the brackets, `reference` for the full, collapsed and shortcut forms (and for a footnote reference `[^n]`, Destination = the label, TargetPath empty; its Raw starts with `[^`). Images are `image`. `<url>` and `<me@x>` are `autolink`; a bare GFM extended autolink in text (`https://...`, `www....`) is `url_mention`, since the author did not write a link; URLs in code spans are `url_mention` too. Raw `<a href>` and `<img src>` (inline or in an HTML block, comments ignored) are `html`, one per tag, ranged on the tag. `[[Page#H|alias]]` is `wikilink`: Destination = the page name, TargetAnchor = the heading, Text = the alias, TargetPath empty (M3b matches stems).
- **Range** is the whole construct in the original bytes (link: `[` through `)` or the label; mention: the mentioned text only, not the backticks).
- **Target normaliser** (`NormalizeTarget`, pure): split at the first `#`; percent-decode the fragment; strip the query from the path, then percent-decode (so `%3F` stays a character of the name); base = repo root for a leading `/`, else the document's directory; `path.Join` collapses `./` and `../`. A scheme (`xx:` with two or more characters, so `C:` is a drive) or `//` makes it external with no path. Pure fragment: TargetPath "". The repo root is ".". **outside_repo is encoded in TargetPath**: a path that climbs out keeps its leading `../` (`OutsideRepo(p)`), because `doc.Link` has no flag and the doc package is out of scope. The fragment is kept as written (no lower-casing); comparing with slugs is the resolver's.
- **Mentions are candidates.** Code spans give a url, command (lexicon in mentions.go `commandTools`, at least two words), path (a `/` or a known extension, only path characters, no spaces; `:12:3` suffix stripped from TargetPath) or symbol (call with parens, or dotted/`::`/`#` members) mention, first match wins. Prose gives path mentions only, and only for words ending in a known extension (`and/or` and `TCP/IP` stay words; `Node.js` is a candidate the resolver will drop). Shell-like fenced blocks (`bash`, `sh`, `console`, no language, ...) give one command mention per command line (`$ ` prompt, comments and continuation lines skipped, trailing `\` removed). Mermaid blocks are m3a-16's.
- **context_supersedes**: the sentence (from the previous `. `/`! `/`? ` to the next, within the paragraph, heading, cell or line) with the link's span replaced by its text, lower-cased, contains `supersed`, `replac`, `obsolet`, `deprecat` or `see instead`. Replacing the span keeps a destination like `replace-guide.md` from triggering it.

## Why
Keeps `parse` pure and the resolver in one place (M3b), loses nothing a later pass needs, and keeps false positives cheap: every mention is checked against the snapshot by M3b.

## Revisit if
M3b wants a real `outside_repo` field on `doc.Link`, or the mention precision on real repos is too low (tighten the prose rule or the lexicon first).
