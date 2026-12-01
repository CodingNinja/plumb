# m3a-19: openapi operations, schemas and fallback

Context: APP_DESIGN §10.4 openapi row: YAML/JSON with top-level `openapi:`/`swagger:`; `api_op` entities and schema names.

Decision:
- Match (score 20, above config's 10) needs a YAML/JSON path and a sniff showing a top-level `openapi`/`swagger` key (column 0 for YAML; up to 4 spaces of indent for JSON). Extract re-checks the parsed root; a file that is not an OpenAPI document is read by the config adapter.
- One `api_op` entity per operation under `paths`: Key = operationId, else `METHOD /route`; Name = Key; Value = `METHOD /route`. A repeated key keeps its first operation. Also an `endpoint` symbol (qualified name `METHOD /route`) per operation, and a `type` symbol per schema (`#/components/schemas/X` or `#/definitions/X`, container = that prefix).
- Content title is `info.title` (title source adapter) when present.
- Path-level `parameters`, `$ref` path items and 3.1 `webhooks` are not read.

Revisit if: the graph needs webhooks, or operations from referenced files.
