# m6b-05: overlays as rendering attributes, and how gutter-only overlays repaint

**Context.** Overlays must toggle without re-installing (APP_DESIGN §10.3). `NSTextLayoutManager.invalidateRenderingAttributes(for:)` removes the rendering attributes it covers (found in testing), so it can't be used to make decorations repaint.

**Decision.** `setOverlays(_:)` removes the previous keys over the document and adds the `ReaderOverlayStyling` attributes per overlay over its installed range. The standard style tints search hits (accent) and diff highlights (ok/watch/act). Claims, findings and references get no attributes there: m6b-10 installs a lens style. The view also adds an invisible marker attribute (`plumb.overlay`) over every overlay's range, or its block's range when it has none, so TextKit repaints exactly those fragments. Decorations get the overlays of their block from a Mutex-guarded surface. When decorations or the appearance switches change, layout is invalidated (a settings change, never background work).

**Why.** Only the affected fragments repaint, and the text storage is never touched (the tests check the object and its content).

**Revisit if** TextKit starts drawing unknown rendering attribute keys, or thousands of overlays make the removal pass visible.
