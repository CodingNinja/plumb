# nav-01: flight geometry follows the live size

Context: spec section 2 says a window resize mid-flight jumps to the end state, and section 4 says the sidebar collapses with the same spring.
The sidebar collapsing changes the container's width during the flight, so the two conflict.

Decision: the container does not jump on resize. Row and detail targets are computed from the container's live size every frame, so the flight follows a sidebar slide and a user resize alike.

Why: jumping would cancel the headline motion whenever the sidebar slides. A user resizing during 450 ms is rare and harmless.

Revisit if: nav-02 wants to tell the container a resize is a user drag (then snap).
