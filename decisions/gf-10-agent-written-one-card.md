# gf-10: one agent-written card per instruction file

- Rule `instructions.agent_written_unreviewed@2` (was @1); instrules engine v3. Title, summary and the singular
  forms follow report WP10 (singular summary worded here: "Line N of `path` was last written by an agent ...").
- Subject: the document (line = its first agent-written line); evidence key: the file's content id; evidence one row
  per line, capped at 20; the text names the first ten line numbers.
- `absolute_unscoped` is untouched (still one card per line).
- Old per-line triage state is orphaned by the new fingerprint. No repository in use has any.
- Fixture: CLAUDE.md in `greenfield_fixture_test.go` had no line the directive extractor recognises, so row 14 could
  never fire. Added three plain lines (use, prefer, should; no path, no absolute word). Asked the PM (#12, no
  answer); took the default.
