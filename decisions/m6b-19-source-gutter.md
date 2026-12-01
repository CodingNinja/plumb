# m6b-19: Source mode line numbers are text, one block per line

Context: Source mode (APP_DESIGN 4.5.9) needs line numbers, read-only, highlighted, progressive over 2 MB, and it must
share ReaderTextView with Rendered mode. The reader's gutter is for overlay markers, and TextKit 2 has no line-number
ruler in the main flow.

Decision: SourceModeBuilder makes one RenderDocument block per file line (id `L<n>`), each starting with the line
number as right-aligned padded text in label.tertiary, then the line's text (the only run with a source range), then
the paragraph separator. The paragraph's head indent equals the gutter width, so a wrapped line continues under its
text. The gutter width comes from the file's total line count (documents.source's first page), so appended pages never
change the width of lines already shown. Synthetic RenderPages (`contentOid` prefixed `source:`, renderer version
`plumb-source-1`, `next_cursor` the marker `source-continues`) let RenderDocument.append do the paging; the marker
never goes on the wire.

Why: no new layout machinery, the SourceMap converts a reading position to and from Rendered mode exactly (the
line's run is verbatim), pages append without reflow, and TextKit's lazy layout keeps a 5,000-line file cheap.

Trade-off: copying a selection copies the line numbers with it (they are text). Revisit if that annoys: mark the
numbers with a non-copy attribute in ReaderTextView's copy path, or move them to a decoration like the code card's.

Revisit if: M3a sends token spans for the whole file (then SourceStructure reads those instead of recovering
code tokens from run colours).
