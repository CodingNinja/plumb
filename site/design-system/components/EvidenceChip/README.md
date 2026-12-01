A small monospaced chip that points at the exact file, line or commit a statement rests on.

Hand-written from `Components/Signals/EvidenceChip.swift` (22px high, radius `ds-radius-s`, `ds-bg-sunken`, `captionMono` text, 8px side padding).

## Rules
- Every claim Plumb makes shows its evidence. If a statement has no chip, ask whether it should be on the page at all.
- The kind is a word ("File", "Code", "Commit", "Test"), not only an icon.
- Long paths truncate in the middle so the file name and line stay visible.
- A 6px `ds-signal-watch` dot at the trailing edge means "changed since it was last checked"; say so in the `title`.

## You provide
Kind, text, a destination, and whether it changed.
