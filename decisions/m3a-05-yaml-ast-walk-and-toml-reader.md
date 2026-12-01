# m3a-05: YAML read through the syntax tree, TOML by our own reader

Context: front matter needs YAML and TOML (APP_DESIGN §10.3); the config and manifest adapters read TOML too (§10.4); AM1 §4.2 names goccy/go-yaml.

Decision:
- YAML goes through `parser.ParseBytes` and we walk the AST ourselves instead of decoding into `any`. That keeps key order and the line of every key (a map decode loses both), never resolves tags (`!!python/...` is read as its plain value), and lets us expand aliases under a node budget (10,000 values) so an anchor bomb becomes `frontmatter_error`. Blocks over 64 KiB are consumed but not parsed.
- TOML is `backend/internal/markdown/toml`, a small reader (TOML 1.0 subset: everything in the card). Its own types (`toml.Value`, `toml.Field`, `*toml.Error` with line and column) are what the config and manifest adapters use; `frontmatter` converts them to `doc.Value`. Dates stay text. Inline tables must be on one line (as in TOML 1.0); nesting is capped at 64.
- A block that does not close is not front matter (a lone `---` is a thematic break), and its length is 0. A block that closes but fails to decode is consumed (`Length` set) with `Error` filled, so body ranges stay exact.
- `Parse` takes normalised text and a `RangeFunc` (`OffsetMap.Range`), not the map, to keep the package decoupled.
- Dates in recognised keys parse to `Date{Year, Month, Day, Raw}`; no clock, no time zone.

Why: determinism, bounded work on hostile input, and one TOML reader for three consumers.

Revisit if: a TOML 1.1 feature (multi-line inline tables) shows up in real manifests, or goccy/go-yaml changes its AST for aliases.
