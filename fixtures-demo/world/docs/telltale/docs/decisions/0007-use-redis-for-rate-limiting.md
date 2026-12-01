# ADR-0007: Use Redis for rate limiting

Status: Rejected

## Context

The fleet API needs per-device rate limiting. It runs on a single box, and the team has no budget for operating more services.

## Options

- Redis through the ioredis client. Rejected: single-box deploy, no ops budget.
- A hosted rate-limit service. Rejected: it adds a network call to every request.
- A counter table in SQLite. Chosen: it reuses the database from [ADR-0004](0004-store-trip-logs-in-sqlite.md).

## Decision

Redis is rejected. Rate limits live in a SQLite counter table.
