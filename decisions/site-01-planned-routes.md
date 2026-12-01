# site-01: links to routes that later tasks build only warn

**Context.** The header and footer link to `/how-it-works`, `/privacy` and `/early-access` (BRIEF 8.1). Those pages
belong to site-04 and site-05, so in site-01's build they don't exist, and the gate's "internal links resolve" check
(BRIEF 9) would fail on every page.

**Decision.** `PLANNED_ROUTES` in `site/scripts/check.mjs` names each route still to be built and its task. A link
to one of them prints `WARN … which site-04 builds; not built yet.` and passes. As soon as the route exists it is
checked like any other link, fragment included. Every other broken link fails.

**Why.** The shell has to link to the real addresses now; creating stub pages in other tasks' files would be
placeholder code and would collide with their work.

**Revisit:** site-06 deletes `PLANNED_ROUTES` (or empties it) once every route has landed, making the check strict.
