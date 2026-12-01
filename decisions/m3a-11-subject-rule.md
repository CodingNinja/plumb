# m3a-11: directive subject rule, modality map and language detector

## Context
APP_DESIGN §10.8 takes the directive subject from NLTagger lexical classes, and §10.17 uses NLLanguageRecognizer. Neither exists in Go (AM1), and the content engine must be pure and deterministic.

## Decision
- **Subject:** the noun phrase after the instruction verb, lowercased, articles (a, an, the) dropped, ending at the first preposition, conjunction, subordinator, dash, comma/semicolon/colon or parenthesis, at most 6 words. After a leading modal cue (never, always, must, should, do not, don't, must not, should not) exactly one word is the verb and is skipped (adverbs such as "ever" first; "try/attempt to" skips the following verb too). "use", "prefer" and "avoid" are the verb themselves. After "only" the next word is skipped only if it is in a small verb list. For an inline cue ("Global mutable state is banned", "Tests must pass") the subject is the phrase before the cue; if empty, the phrase after.
- **Modality:** never, do not, don't, must not, is banned, is not allowed, is forbidden -> must_not; always, must, only, is required -> must; should -> should; should not -> avoid; prefer -> prefer; avoid -> avoid; use -> should. `info` is never produced by this extractor.
- **Scope of reading:** sentences of paragraphs, list items and block quotes; not headings or table cells; questions skipped. A "Label:" lead-in and fillers (please, you, we) before a leading cue are ignored for matching but kept in the text.
- **is_absolute:** the sentence has never/always and none of in, under, for, when, until, unless, if (spec), plus except, expires, temporary, temporarily, or an ISO date (expiry).
- **subject_tokens:** one fixed table (package managers, reactive/UI/web/server frameworks, test runners, databases) plus commands and paths from code spans. doc.SubjectTokenKind has only package_manager, framework, command, path, so test runners and databases are `framework`; `directives.Category(token)` returns the finer category (package_manager, reactive, ui_framework, web_framework, server_framework, test_runner, database, command, path) for instructions.conflict@1. Word-like names (Combine, Observation, Express, Spring, ...) match case-sensitively in prose and in any case inside code spans.
- **Key:** `directives.Key(docUID, text) = hex sha256(docUID.String() + Normalise(text))`; Normalise lowercases, collapses whitespace, strips a list marker and trailing punctuation, and is idempotent.
- **Language:** `lang.Detect` returns a BCP 47 tag or "unknown". Script shares first (kana anywhere with at least 30% kana/Han/Hangul letters -> ja; Hangul -> ko; Han alone -> zh; Cyrillic -> ru, uk with Ukrainian-only letters; el, ar, he, th, hi), then stop-word scores for en, de, fr, es, it, nl, pt (plus a hit for each language-specific letter). Unknown below 12 letters, 5 words, 2 hits, 18% of words, or a margin under 1.5x over the runner-up. Code, URLs, paths and HTML are stripped (`DetectMarkdown`) or excluded by span kind (`DetectBlocks`).

## Why
Deterministic, dependency-free, testable; thresholds are tuned so the 13-word German and 7-word Japanese docs in the nonEnglish fixture are recognised while a lone shared word is not.

## Revisit if
Conflict checks need categories as a doc enum (add test_runner/database kinds in doc), real agent files show frequent wrong subjects (add verbs to the list), or a language is missing from the stop-word table.
