# m4-16: doc -> config_key / fact edges and nav entries are not built yet

## Context
The card lists doc -> config_key / fact edges and nav entries from the config adapter.

## Decision
- link_resolutions stores no config key or fact for a mention: a resolved command mention has no target at all and
  symbol keys are code symbols. links@1 therefore writes no config_key / fact edges. The engine's output type already
  takes any node kind, so adding them later changes only the adapter input.
- The config adapter (adapters/config) exposes key paths and facts but no nav entries for mkdocs, docusaurus or
  vitepress. `Roots(docs, nav)` takes the nav paths as an argument; the callers pass nil until an adapter provides
  them. The other roots work as specified.

## Why
Neither is derivable from stored data; building a second YAML/JS nav parser in this task would exceed its scope.

## Revisit if
A config adapter task adds nav entries, or M5 stores mention targets for facts.
