# m6b-19: Source highlighting reads the built render document, never the markdown

Context: AM1 section 7 forbids markdown parsing in Swift. Source mode still wants headings, frontmatter, fences,
links and code tokens coloured.

Decision: `SourceStructure` is read from the RenderDocument the reader already built: block kinds and source ranges
(headings), `meta.frontmatter.range`, the source ranges of runs that carry a link target, and for code blocks the
code text plus the token classes the core sent. The built code runs carry only a colour (CodeBlockExtension maps
class to Color.ds.syntax.*), so the class is recovered by matching run colours against CodeSyntax's palette; one
table stays the only class-to-colour mapping. Fence lines are the lines of a code block that are not its code lines:
a block with as many file lines as code lines has no fences (an indented block), otherwise one line precedes the
code, and a file line is coloured as code only when it equals the code line it stands for (so a fence inside a list
item stays plain). Links colour their text run only (the tree's link run), not the `](target)` part, because the
tree has no range for it in the built text.

Why not parse: it would be a second, divergent parser. Why not wait for token spans: M6a/M3a do not send file-level
spans yet; the structure is a value, so a span source replaces the init without touching the builder.

Revisit if: the render tree gets an inline range for the whole link or a file-level token list.
