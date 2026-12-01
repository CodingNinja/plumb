# m0b-09: what the hook's one request is, and the briefing index name

**Context.** The catalogue has no duplicate-guard operation yet (M8). APP_DESIGN names the briefing index `roots.json` in section 8.3 and `index.json` in other places.

**Decision.** PreToolUse opens the local door (WebSocket on the Unix socket, plumb.v1+json, no compression), sends `session.hello` and one `system.ping` carrying the session id, all inside a 250 ms context; any error means fail open (exit 0, no output) and the event is spooled. When the real operation exists, only the method and params in `RequestOverSocket` change; the timing measured here (hello plus one request, about 8 ms) is the cost. SessionStart reads `run/briefing/roots.json` (`{realpath root: file name}`), longest whole-path-element match of `realpath(cwd)`, and prints `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":...}}`. A file name that is not a plain base name, starts with a dot, is `roots.json`, or a briefing over 4 KiB or invalid UTF-8 gives no output. The path sanitiser stays in the app that renders the briefing (the hook prints the file verbatim). The staleness rule (index older than 10 minutes) needs the index generation, which the hook does not have; the app must remove or rewrite the file.

**Why.** Spec section 8.3 (newer text) names roots.json; the Swift hook also had no sanitiser call at read time.

**Revisit if** the app prefers `index.json` (rename one constant), or the duplicate guard needs a streaming reply.
