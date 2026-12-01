# ADR-0007: Use SQLite

## Status

Accepted

## Context

We need an embedded store. The index is rebuilt from git.

## Decision

We will use SQLite with WAL. Writes go through one connection.

## Consequences

Startup is fast. Backups are file copies.
