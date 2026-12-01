# fp-47a: secret scanner choices

Date: 2026-11-29. Ticket fp-47a (APP_DESIGN §13.4).

- **One finding per distinct secret value per document.** The evidence key is the placeholder's `<rule>#n`, so
  the same key pasted twice is one card (detail `count` says how often), and two different keys are two cards.
- **Placeholder numbering** `⟦REDACTED:<rule>#n⟧` is per document: the same value gets the same n everywhere in
  that document; distinct values of a rule are numbered in order of first appearance.
- **Stored partial form.** The finding detail carries `masked` = first four and last four characters with `*`
  between (the entropy fixture's contract), and all `*` when the secret is shorter than 20 bytes. The value
  itself is never in the title, summary, fix prompt, excerpt or detail.
- **Instruction files are scanned for secrets.** They stay exempt from "text aimed at AI agents", but a key in
  CLAUDE.md is just as readable; the derive adapter now reads their bytes.
- **Never-read files** (§13.4: `.env*` except `.env.example`, `*.pem`, `*.p12`, `*.key`, `id_rsa*`,
  `credentials*.json`, `*.keystore`) are not read by the safety engine at all (`secrets.NeverRead`).
- **Excerpts of the existing agent-text rule are masked too**, so a key on such a line cannot reach storage
  through that rule.
- **False-positive guards** (beyond §13.4's entropy > 3.5 and length ≥ 16 for generic assignments): generic values
  must mix letters with digits or both cases; example values (`<token>`, `${VAR}`, `changeme…`, `password`,
  `…example…`, paths, URLs) are not flagged for generic, bearer and URL-password rules; private-key blocks need
  an END line and a real base64 body; OpenAI-style, Slack and bearer values need entropy > 3.0. Provider keys with
  fixed shapes (AKIA, ghp_, AIza, …) are always flagged, AWS's documented example key included.
- Engine version safety@2 → safety@3, so existing indexes derive the new rule.
