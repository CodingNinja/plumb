### m0-base32-alphabet · 2026-11-13 · M0 · Base32 is RFC 4648 lowercase, unpadded
Context: §9.1 says `base32(sha256(...))[0..<20]` without naming the alphabet.
Decision: RFC 4648 alphabet (a-z, 2-7), lowercase, no padding. Implemented in PlumbCore/Base32.swift and tested against the RFC vectors.
Why: Most conventional; record names and doc ids stay lowercase and URL-safe.
Revisit if: a companion/CloudKit constraint needs another alphabet.
