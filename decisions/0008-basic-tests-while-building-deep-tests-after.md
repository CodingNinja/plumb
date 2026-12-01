# Basic tests while building; deep tests after

Date: 2026-11-28 · By: @conduit

## Decision

During development every ticket writes basic, high-level tests (happy path plus the one key failure) and runs only its own package tests and acceptance checks, never the full suite and no reruns of passing tests. Deep, full-depth test suites are written once the product is built. Acceptance checks that demand exhaustive coverage may be narrowed to the basics.

## Why

PO 2026-11-28: 'don't bother running so many tests during development... just write tests that cover basic stuff, not deep... full depth tests are important when we're built, right now high level validation style are fine'.
