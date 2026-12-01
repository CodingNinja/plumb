# m8a-03: minimal #16 sanitiser, wrapper and token estimate

## Context
M8a's knowledge results carry repository text to an agent (APP_DESIGN §12.2, §15.3 #16). engines/sanitize (m5-26) does
not exist yet.

## Decision
`service/knowledge` holds the minimal helpers, exported for knowledgesearch (m8a-04) and the bridge (m8a-05):
`Clean` (drops C0/C1 controls except newline and tab, bidi U+202A-202E and U+2066-2069, invisibles U+200B-200F,
U+2060-2064, U+FEFF, tag characters U+E0000-E007F), `SafePath` (`^[A-Za-z0-9._/-]{1,120}$`), `Wrap`
(`<untrusted-repo-content id="path#anchor">`, any-case closing tag in the text rewritten to `&lt;/untrusted-repo-content`;
an id part that is not SafePath is left out) and `EstimateTokens` (ceil(bytes/4), constant `BytesPerToken`).
Titles, headings, paths and anchors in results are Clean'ed too (data positions only).
**engines/sanitize (m5-26) replaces Clean and SafePath when it lands.**

## Why
Hard invariant #16 binds M8a in its minimal form; a local helper keeps the handlers transport-free and lets m5-26
swap one implementation.

## Revisit if
m5-26 lands (replace Clean/SafePath, keep Wrap's id rule), or a client needs paths that are not SafePath in results.
