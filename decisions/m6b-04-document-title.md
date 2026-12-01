# m6b-04: the document title reaches the builder through RenderContext

**Context.** APP_DESIGN §5.3.2: an H1 is not repeated when it equals the document title, which the reader header shows. The render tree has no title (DocumentDetail.title from documents.get has it; RenderPage only carries frontmatter), and Core's `RenderBuilding.build(firstPage:context:extensions:)` has no title parameter.

**Decision** (lead answer A, 2026-11-25, with a grant of `Sources/PlumbRender/Core/RenderContext.swift`). `RenderContext` gains `public var documentTitle: String?` (default nil). It is Hashable, so it is part of the RenderService LRU key, and it flows through RenderBuilding unchanged. m6b-06 sets it from DocumentDetail.title. A top-level level-1 heading whose plain text (the tree's text inlines, breaks as spaces) equals the title, after trimming whitespace, builds an empty Block: the block stays in the document (one Block per wire block; anchors still land on it, at the next block's offset) but draws nothing. Nested headings and H2-H6 are never suppressed; nil keeps every heading.

**Why.** The alternatives were a RenderService-only API (the session goes through the protocol, so the title would never arrive) or the frontmatter `title` (not what the header shows: fixtures-demo titles come from DocumentDetail).

**Revisit if** the header can show something other than DocumentDetail.title, or the daemon starts marking the title heading in the render tree (then read that instead of comparing text).
