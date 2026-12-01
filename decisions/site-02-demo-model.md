# site-02: what the example's code says, and what "Fix it in the document" writes

## Context
BRIEF 8.3 gives the check's three rules and the copy gives the document's sentences, but not the code, nor what the
document should say once the settings file is gone.

## Decision
- The code (`src/lib/demo/project.ts`) is eleven lines of C: `#define POLL_HZ 10`, `int parse_packet_v1(...)`, and
  `gateway_start`. The files are the document, `config/trim.toml`, `src/gateway.c` and `src/trim.h`.
- "Fix it in the document" replaces the backticked part with what the code has: the closest function by edit
  distance (`parse_packet_v2()`), the constant's value (`20`), and, for a deleted settings file, the code file that
  now defines the settings (`src/gateway.c`).
- The check is real: it reads the document as it now reads. Undoing a change after fixing the document finds the
  document out of step the other way (for example it now says `parse_packet_v2()`), as Plumb would.
- A card that stops being true for any reason (fixed in the document or the change undone) is replaced in place by
  "Fixed. Plumb noticed by itself.", which leaves after 2.4 s (a 0.3 s fade, a cross-fade under Reduce Motion).

## Revisit if
The lead wants different sample code, or wants undoing a change after a fix to restore the document too.
