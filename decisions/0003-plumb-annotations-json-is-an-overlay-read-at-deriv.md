# .plumb/annotations.json is an overlay read at derivation; ledger wins

Date: 2026-11-28 · By: @conduit

## Decision

The file is written only by annotations.export after a diff preview (consent share_annotations). The daemon reads it as an input merged at the ledger snapshot; ledger rows win on conflict; it is not copied into the ledger. plumb annotations import reports what is in use (an-02, an-06).

## Why

Keeps the repo file and the ledger separate so revoking or editing the file is never a data-loss event; matches APP_DESIGN 9.5.
