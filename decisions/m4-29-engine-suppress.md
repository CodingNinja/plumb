# m4-29 engine-suppress: matching semantics

Context: suppressions (human only, schema CHECK; ledgerview refuses agent rows) must suppress precisely (invariant #12).

Decisions:
- Every non-empty field of a suppression (rule id, category, doc, path glob, intent) must agree with the finding (AND).
  The rule id is compared exactly, version included (`orphan.no_inbound@1` does not cover `@2`).
- A suppression with neither rule nor category matches nothing and is logged, so does one whose glob does not compile.
  A doc or intent scope on a finding whose subject is not a document never matches; a glob on a finding without a path never matches.
- Expiry: `expires_at < as_of` suppresses nothing; equal still applies; NULL/0 never expires.
- Doc ids (suppression and finding subject) are collapsed through ledger doc_aliases (one hop) before comparing.
- Glob is a hand-written gitignore subset (no regexp): `**` spans segments, `*` `?` `[a-z]` `[!x]` within one, `\` escapes;
  no slash in the pattern means any depth, a leading `/` anchors, a trailing `/` is ignored (files match through parents);
  a pattern matching a directory covers everything below it; `!` negation is not supported.
- The engine reads findings through Env.Findings, so it must run after the findings engine; it declares reads on findings.* columns.

Why: smallest rules that keep #12 true and never suppress more than the user scoped.
Revisit if: the product wants negated globs, or rule-name-only (versionless) suppressions.
