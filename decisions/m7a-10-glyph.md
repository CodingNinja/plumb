# m7a-10: the menu bar glyph is four hand-authored custom symbols

Context: APP_DESIGN 4.10 and 5.6 want a template `plumb.bob` with `.tilted`, `.tilted.dot` and `.paused` variants.
The task allowed a Shape-drawn NSImage fallback if the symbols did not render.

Decision: no fallback was needed. `Resources/MenuBar.xcassets` holds four `.symbolset` folders, each with one
hand-written SVG (Ultralight, Regular and Black groups in S, M and L, all the same outline) built from polygons by
a small generator (string, weight, tilt of 12 degrees about the string's top, a 6pt dot, a bar above the bob).
Checked by running `actool` on the catalog (no warnings, 36 "Vector Glyph" renditions) and loading the compiled
`Assets.car` through a bundle: all four come back as `NSImage` with `isTemplate == true` and draw as expected.
`MenuBarGlyph` uses `Image(name, bundle: .module).renderingMode(.template)`.

Why: a symbol follows the menu bar's tint, weight and size with no code; one drawing path for all states.

Limit: `make test-shell` builds with the native build system, which copies `.xcassets` uncompiled (same cause as
decisions/m6b-01-swiftbuild.md), so `Image` cannot be rendered in these unit tests. The tests cover the state to
symbol-name mapping; the rendering check above was done by hand with actool.

Revisit if: the artwork is replaced by the designer's exported symbols (same names, drop-in), or the menu bar
shows the glyph clipped at 18pt (adjust the margins in the SVG groups).
