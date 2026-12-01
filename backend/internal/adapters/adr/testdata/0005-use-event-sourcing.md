# 5. Use event sourcing for the order service

Date: 2024-03-14

## Status

Accepted

## Context

The order service must keep a full audit trail and rebuild any past state. Updating rows in place loses history.

## Decision

We will record every order change as an immutable event and derive current state from the event log.

## Consequences

Reads need projections. The team must learn the pattern.
