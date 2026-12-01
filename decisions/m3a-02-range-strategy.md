### m3a-02-range-strategy · 2026-11-25 · M3a · Where each Markdown node's byte range comes from
Context: V54 asks whether goldmark gives the source ranges that sections, anchors, links, code blocks and render blocks need (APP_DESIGN §10.3). Goldmark v1.8.7 records text segments, the content lines of leaf blocks and a start offset (`Pos`) for most nodes, but no end offset for any construct with markers. markdown/ranges combines those with a post-pass over the raw bytes. Ranges are over the NORMALISED text; m3a-03's offset map turns them into `doc.SourceRange`.
Decision: `ranges.Compute(src, root)` gives every node one `Entry{Full, Inner, Dest, Info}` (half-open spans that never include the final newline). Full is the whole construct with markers; Inner is its content. A block's Full starts after indentation and container prefix. Where each span comes from ("goldmark" means a segment, `Lines()` or `Pos`; "post-pass" means read from the raw bytes):

| Kind | Full start | Full end | Inner / Dest / Info |
|---|---|---|---|
| paragraph (and TextBlock) | goldmark lines | goldmark lines | = Full |
| indented code | goldmark lines | goldmark lines | lines |
| HTML block | goldmark lines | lines or ClosureLine | = Full |
| raw HTML | goldmark segments | goldmark segments | = Full |
| text | goldmark segment | goldmark segment | = Full; post-pass moves goldmark's leftover-closer text ("*a**") off the emphasis it overlaps |
| heading, ATX | post-pass: the "#" run before the text (Pos is wrong after a part-used tab) | post-pass: end of line | text: goldmark lines (excludes `{#id}`) |
| heading, setext | goldmark lines | post-pass: the underline line | goldmark lines |
| thematic break | goldmark Pos (tab-corrected) | post-pass: end of line | = Full |
| blockquote | goldmark Pos (tab-corrected) | post-pass: max(first line, last child) | children |
| list, list item | goldmark Pos (tab-corrected) | post-pass: max(marker, last child) | children |
| fenced code | goldmark Pos (tab-corrected) | post-pass: closing fence line, if the next line is a fence of the same char, at least as long, where no other block starts | goldmark lines; Info: goldmark segment |
| link definition | goldmark Pos | goldmark lines, extended by post-pass (multi-line labels) | label and Dest: post-pass |
| table | goldmark Pos | post-pass: last row, or the delimiter row for a header-only table | = Full |
| table row | goldmark Pos | post-pass: end of line | = Full |
| table cell | post-pass: Inner plus the blanks to its pipes | post-pass | goldmark lines (trimmed); padding cells: post-pass, empty at the row end |
| footnote definition | goldmark Pos | post-pass: max("]:", last child) | children |
| code span | goldmark Pos | post-pass: the closing backtick run of the same length | post-pass |
| emphasis, strikethrough | post-pass from the children (Pos is the start of the whole run, wrong for "***a***") | post-pass | children; level from goldmark (emphasis) or counted tildes bounded by the siblings (strikethrough) |
| link, image | goldmark Pos | post-pass: "]" after the text, then "(dest "title")", "[label]" or "[]" | text: post-pass; Dest: post-pass for inline links, the matching definition's Dest for reference links |
| autolink | goldmark Pos for "<...>"; post-pass search for extended autolinks (Pos can be the byte before) | goldmark Label length | Dest = Inner = the URL |
| task checkbox | goldmark Pos | Pos + 3 | the mark byte |
| footnote reference | goldmark Pos (skipping the "!" goldmark emits as text) | post-pass: "]" | label |

Goldmark's synthetic nodes (document, footnote list, backlinks) get no entry. Post-pass scans mirror goldmark's own rules (backslash escapes only before ASCII punctuation, `util.IsSpace` ends a destination, "<...>" stays on one line) and, across a line break inside a block, jump to goldmark's next line segment so container prefixes are skipped exactly.
Why: goldmark is the parser AM1 §4.2 chose, and its segments are exact where they exist; patching ends from the raw bytes is far smaller than a second parser. Every rule is pinned by the testdata corpus (each expected span checked by slicing the input) and by FuzzCompute, whose invariants (every node has an entry, spans nest, each construct starts and ends with its required bytes, destinations equal goldmark's decoded ones) found the tab, leftover-delimiter, footnote and lazy-line cases listed above.
Revisit if: goldmark adds end positions (then drop the post-pass for those kinds), Plumb enables another goldmark extension (its node kinds need rows here), or a range consumer needs trailing empty ">" lines inside a blockquote's range (they are left out: a blockquote ends at its last child).
