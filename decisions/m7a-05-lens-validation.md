# m7a-05: lens validation and fallback

Context: lenses are data (APP_DESIGN §8.6) with an anti-hiding rule; the catalog is compiled, so key checks differ under plain `swift test`.

Decision: `LensCatalog.build` decodes `Resources/Lenses/build.json`, validates (home has criticalAndHighFindings and contestedSourcesOfTruth; sidebarOrder is the nine rows minus hidden; title and terminology keys exist in Lenses.xcstrings) and on any failure logs and returns the compiled Build definition. `terminology` maps a term to a catalog key. The Today predicate `showsInToday` always keeps Critical/High and conflict kinds; it only hides session receipts when the lens turns session notes off. Sidebar rows are written in JSON by short names (`agentContext`, `findings`).

Why: a lens changes emphasis, never truth; a bad shipped lens must not break the app.

Revisit if: Learn (M13 #5) needs filters that depend on document kinds Today items do not carry.
