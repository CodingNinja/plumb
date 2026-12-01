# site-05: the form wakes up from a page module, not client:idle

Context: BRIEF 5 allows 0 KB of JavaScript before the page is usable, and the gate fails any render-blocking script.
Astro's `client:*` directives add inline classic scripts (the island loader), 2.1 KB on /early-access, which the gate
counts as blocking.

Decision: the page renders `EarlyAccessForm` on the server (complete HTML, a real form) inside `#ea-root`, and a
deferred module script in the page imports the form and `hydrateRoot` (`react-dom/client`, which site-02 aliases to Preact compat) and calls `hydrateRoot` from `requestIdleCallback`.
The form uses fixed ids (one form per page) and the root has no whitespace around the component, so the server and
browser markup match (no hydration warning; checked in Chromium).

Why: nothing blocks the page; the form works with script off and before script arrives; no budget weakened.

Revisit if: Astro offers a non-inline island loader, or another page needs an island (then share a small helper).
