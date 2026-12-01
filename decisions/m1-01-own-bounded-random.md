### m1-01-own-bounded-random · 2026-11-13 · M1 · SeededRNG does not conform to RandomNumberGenerator
Context: Fixtures must be byte-identical for the same (seed, profile, generator_version). The standard library's `Int.random(in:using:)` and `shuffled(using:)` algorithms are implementation details that can change between toolchains.
Decision: xoshiro256** seeded through SplitMix64, with its own Lemire bounded integer, `chance`, `pick` and Fisher-Yates `shuffled`. It deliberately does not conform to RandomNumberGenerator, so nobody can route randomness through the standard library. Every scenario gets its own stream, derived from (seed, scenario name, label) through FNV-1a, so adding or reordering scenarios never shifts another scenario's output.
Why: A toolchain upgrade must not silently change every fixture hash.
Revisit if: never for the generator. A different generator would be a generator_version bump.
