# Minimal tests while building (PO 2026-11-28 evening)

Date: 2026-11-28 · By: @conduit

## Decision

Builders write at most one or two basic tests per ticket and run only those plus the ticket's checks. Test-only tickets (fp-06d, fp-06e, fp-06f, fp-27e, t-14, t-17) are held until the test pass tomorrow; feature tickets no longer wait on them.

## Why

PO: 'don't bother with a bunch of tests, we want minimal tests to get us moving. we'll write tests tomorrow when our tokens reset'

## Revisit if

2026-11-29: unhold the test tickets and the deep-test holds (fp-07c, fp-08b/c/d)
