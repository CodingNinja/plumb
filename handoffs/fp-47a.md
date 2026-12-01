# fp-47a: secret scanner and safety.secret_in_doc@1

## Done
- `backend/internal/secrets` (pure, no I/O): `Scan(text) []Hit{Rule, Start, End}`, `Mask(text)`, `Redact(text)`
  (hits + stable per-document placeholders, `Text(from, to)` masks any range without leaking a cut secret),
  `Placeholder`, `Partial`, `Entropy`, `NeverRead(path)`. Rules: AWS, GitHub (ghp_/gho_/ghu_/ghs_/ghr_,
  github_pat_), Anthropic, OpenAI, Slack, Google, Stripe, private-key blocks, JWTs, bearer headers,
  scheme://user:pass@ URLs, generic secret/token/password/api_key assignments (entropy > 3.5, length ≥ 16).
- `safety.secret_in_doc@1` registered in engines/safety; copy: "A password or key is written in this document.
  Anyone who can read the repository can read it." plus what kind and the line, and the masked excerpt as evidence.
- Agent-text excerpts are masked too. Derive adapter reads instruction files (for secrets), never reads
  `.env`-style files, declares both rules, version 2.
- Tests: secrets (each rule positive/negative, placeholders, partial, never-read), safety (ticket example, no
  leak anywhere in a candidate), derive (real entropy-secrets fixture: 2 masked findings matching expectations;
  3,653 documents of the other fixtures: none).

## Not done
- Masking in capsules, MCP and companion excerpts: fp-47b (reuse `secrets.Redact`).
- Choices recorded in decisions/fp-47a-secret-scanner.md.
