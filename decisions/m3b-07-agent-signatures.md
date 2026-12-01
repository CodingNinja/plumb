# m3b-07: AgentSignatures.json (attribution rule 3)

## Context
§10.2 rule 3 attributes a commit to Codex, Cursor, the Copilot coding agent or Gemini from data, so signatures can change
without a release (§18.3, V19). Research date: 2026-11-25 (web search; mostly forum and third-party sources, so each
entry says how firm it is). The file is `backend/internal/engines/attribution/AgentSignatures.json` (embedded, versioned).

## Decision
Matches are case-insensitive and exact (email suffixes and body markers aside). Identity fields are checked against the
author; the committer fields exist in `Meta` but the history walk does not carry them (see below).

| Kind | Signature in the file | Source (date seen) | Confidence |
|---|---|---|---|
| codex | `Co-authored-by: Codex <noreply@openai.com>` trailer (default of the `commit_attribution` setting; "" turns it off) | openai/codex PR #11617 (merged 2026-02-17) and https://codex.danielvaughan.com/2026/03/28/codex-cli-commit-attribution/ (third-party summary; OpenAI config reference names the key) | medium: not read from OpenAI docs directly |
| cursor | `Co-authored-by: Cursor <cursoragent@cursor.com>` trailer; body marker `Made-with: Cursor` | https://forum.cursor.com/t/disable-auto-co-authored-by-cursor-on-agent-commits-or-make-it-opt-in/168258 (2026-08-13, quotes the exact trailer); https://forum.cursor.com/t/allow-disabling-made-with-cursor-commit-trailer/154494 and .../autonomous-commit-attribution/157699 (staff confirm the `Made-with: Cursor` trailer and that cloud agents author as Cursor Agent) | medium-high. The cloud agent authors as "Cursor Agent", but no source quotes its author email, so no identity entry |
| copilot | author name `copilot-swe-agent[bot]`; author address ending `+Copilot@users.noreply.github.com` | https://discuss.python.org/t/cla-bot-and-ai-agents/106635/8 (a real `git log` line: `Author: copilot-swe-agent[bot] <198982749+Copilot@users.noreply.github.com>`); GitHub changelog 2026-03-20 and 2026-04-03 (agent commits are authored by Copilot and signed) | medium: one observed commit, the numeric id prefix varies, hence the suffix |
| gemini | none | searches found no Gemini CLI commit trailer, bot identity or marker in Google docs or issues | not verifiable: the entry exists with no patterns, so it matches nothing |

Deliberately left out: `Co-authored-by: GitHub Copilot <copilot@github.com>` (added by VS Code's Copilot integration, not the
coding agent; recording it would attribute human editor commits to the cloud agent), `chatgpt-codex-connector[bot]` and any
Gemini guess (unverified). Add them to the data file when a source is cited here.

Rule 2 (Claude Code) moved from `git/history` to `engines/attribution` unchanged (one implementation); `agent_rule` is
`trailers` for rule 2 and `signatures` for rule 3. Rule 2 runs first, then the agents in file order; first match wins.

Committer identity: `git log`'s format in git/history (`logFormat`) carries author name/email only, so history passes
the author identity (lead answer 2026-11-24). `Meta` has the committer fields for when the format grows.

## Why
Data, not code, because signatures drift (the Cursor and Codex trailers both appeared in 2026); no guessed entries
because a false attribution is worse than none (never inferred, never from writing style).

## Revisit if
A source for Gemini, the Codex cloud bot or the Copilot author email format appears, V19 is re-run, or committer
identity enters the log format.

## Body markers match whole lines only

A body marker (for example `Made-with: Cursor`) counts only when it is a complete line of the message body (surrounding whitespace and CR ignored), because it is a trailer and not free text. A human commit that quotes the text inside a sentence is not attributed.
