# m6b-12: table attachment view

## Context
APP_DESIGN §10.3: tables are never NSTextTable; an attachment view provider hosts a SwiftUI Grid. The render tree holds cells as inlines with ranges but no source text, and SwiftUI has no row/column accessibility modifiers.

## Decision
- `TableExtension` emits one U+FFFC attachment line (like Mermaid); `TableAttachmentProvider` hosts `TableView` (ScrollView + Grid) in an NSHostingView. Width = min(grid natural width, offered width); past the 840 wide measure it scrolls.
- Column alignment: explicit left/center/right from the tree wins; otherwise right when every non-empty body cell is flagged `numeric` by the daemon (never text parsing). Numeric cells get tabular digits via the font's number-spacing feature.
- Cell text goes through the core `InlineRenderer` (`.tableCell` / `.tableHeader` specs), then is bridged to a SwiftUI-drawable AttributedString.
- Copy as Markdown is rebuilt from the tree (cells' inline markup, alignment row, `|` escaped), as the tree carries no source text. Copy as TSV uses plain text, tabs/newlines in cells become spaces.
- Accessibility: grid labelled "Table, N columns, M rows"; header cells carry the header trait; each body cell label names its column header and row.
- The measured size cache is keyed by the table model and context, not the block id (ids repeat across documents).

## Why
Keeps TextKit lists of attachments simple and honours the tree as the only source of truth.

## Revisit if
True AXTable semantics (AXRows/AXColumns) are required: needs an NSHostingView subclass with cell frames. AX1+ reflow is iOS (M10).
