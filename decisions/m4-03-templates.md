# m4-03: title and fix-prompt template syntax

Context: §10.12 shows per-rule deterministic fix prompts with `{name}` placeholders and one conditional, `{renamed_to? "It now lives at `{renamed_to}`." : "Its replacement appears to be `{candidate}` (evidence: {evidence})."}`.

Decision (RenderTemplate, CheckTemplate):
- `{name}`: name is `[a-z][a-z0-9_]*`; a name missing from the values map is an error; an empty value renders empty.
- `{name? "then" : "else"}`: "then" when the value is present and non-empty, else "else". Branches are double-quoted, may contain `{name}` placeholders, `\"` and `\\` escapes, and no nested conditional. Spaces around `?`/`:` are optional. Only the branch taken needs its values, but both must be well formed.
- `{{` and `}}` are literal braces; a lone `}` or anything else after `{` is a syntax error. ValidateRules runs CheckTemplate on every rule's title and fix-prompt template, so a bad template fails at startup, not at render time.
- findings.explanation is `{"summary","signals":[{"id","detail","data"?}],"suggestion","fix_prompt_template"}` (index.sql's key names); fix_prompt_template holds the rendered prompt for that finding, which is what agents copy. Signal data is RFC 8785 canonical and omitted when nil; json/v2 Deterministic.

Why: the smallest syntax that covers §10.12's example; escaping braces by doubling is the convention of Python's str.format and .NET composite formatting.

Revisit if: a rule needs loops or nested conditions (prefer computing the text in the engine and passing it as a value).
