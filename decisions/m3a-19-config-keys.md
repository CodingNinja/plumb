# m3a-19: config adapter reads keys, never .env, withholds secret-looking values

Context: APP_DESIGN §10.4 gives the config adapter `*.yaml|*.yml|*.json|*.toml|.env.example` and key paths to 3 levels as `config_key` symbols.

Decision:
- Every key at levels 1-3 is emitted, parents included (`trim` and `trim.rate_hz`), as a `config_key` symbol (qualified name `a.b.c`, range = key to end of its value) and as a `config_key` entity whose Value is the scalar as written (at most 200 bytes). Sequences are not descended into.
- `.env` and every `.env.*` except `.env.example` never match. `.env.example` gives keys only: no entity Value, and the symbol signature is the key.
- A key whose name looks secret (password, secret, token, credential, api key, private key, auth) gets no entity Value, because config files in repos sometimes hold live values.
- Malformed input or a non-mapping root yields a Content and no keys (a half-read file would report a wrong key set); files over 2 MiB are source_only. YAML merge keys (`<<`) and aliases are not followed; only the first document is read; JSON must be strict (no comments, no trailing commas), so JSONC files give no keys.
- The tree reader (`config.Parse`, `Node`, `Entry`) is exported and shared with the openapi adapter.
- Match score 10: below source (20), so the manifest adapter must claim its files higher.

Why: keys are what documentation can drift from (the telltale `config-keys.md` scenario); values are detail and a leak risk.

Revisit if: the manifest adapter wants the same tree (reuse `config.Parse`), JSONC is wanted (add a lenient reader), or multi-line TOML strings need exact end lines (the TOML reader records start lines only, so an entry ending in a multi-line string ends on the string's first line).
