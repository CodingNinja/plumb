# pf-10b: page header layout on the main thread

**Result:** the page header's layout cost is down by 98% in the header bench, and the main thread's CPU time
inside hangs is down by 35–52% on the System and document pages, measured while the machine was busier than
before. The "no hang over 100 ms" line is **not met**. The machine was at load 57–79 on 10 cores during the after
recording, and the main thread had a CPU for only 7–21% of each hang. Most of every remaining hang is time spent
waiting for a CPU. Nothing on screen changed.

## What the profile showed

pf-10's Time Profiler traces put most main-thread time in hangs in SwiftUI's size passes for the list page header.
`tools/perf/app/HeaderBench` (update mode: list page header with categories and the mark key over a lazy list, with
counts changing between passes) timed one size pass of each part on its own:

| Part | Before (ms CPU per pass) | After |
|---|---|---|
| Whole header (title, mark key, buttons, categories) | 1,707 | 27 |
| Title row alone (`ListHeader`) | 1,218 | 192 (before the mark key fix) |
| Category bar alone (`CategoryBar`) | 112 | 22 |
| Mark key alone (`MarkKeyBar`) | about 170 | 6 |

The bench's numbers are p50 of 15 passes at 900 pt, at loads 14–28. They swing with load, so read them as ratios.

All three had the same cause: a `ViewThatFits` over several full copies of the same views. SwiftUI keeps every
candidate alive and measures them again on each size pass. AppKit runs several size passes per window layout,
including a zero-width pass for the window's minimum size that tries every candidate. A count changing while
plumbd indexes starts the whole thing again. `ListHeader`'s two candidates each held a `MarkKeyBar`, which had five
candidates of its own, so the marks were measured about ten times per pass.

## The fix

- `ListHeader` (Components/CategoryBar.swift) uses `ListHeaderLayout`, a custom `Layout` that holds one copy of
  the title, mark key and buttons. It measures the title and buttons once at their natural size, then puts
  everything on one line or stacks it. The rules are the same as the old `ViewThatFits`.
- `CategoryBar` shows one form: large capsules, smaller capsules, names only, or wrapping. It picks the form from
  the bar's width. A hidden copy measures the three one-line widths and is `Equatable` on names, symbols and
  selection, so a count changing does not measure it again. The bar's minimum width is zero, so the window's
  zero-width pass measures one row.
- `MarkKeyBar` works the same way. It shows one row (all marks, 6, 3 or 1 and "N more", or the title alone),
  chosen from the line's width. A hidden copy measures the candidate rows only when the marks change.
- No look changes. HeaderBench's `render` pictures at 1100, 760, 520 and 320 pt, light and dark, are
  byte-identical before and after. They include the mark key's "1 mark and N more" and title-only forms, and the
  category bar's wrapping form. VoiceOver labels, hints and tooltips are unchanged.

## App traces, before and after

Recorded with `APP_TRACE_PROFILE=1 tools/perf/app/trace-gated.sh` (tools/perf/app/README.md): the Debug app
against a plumbd from this checkout on the read bench snapshot, 20 s per page. The before run is pf-10's after
run (`app-pf-10b-before.json`; Today from pf-10's after3, because its after2 Today run never opened the page). The
after run is `app-pf-10b-after.json`. Samples are 1 ms Time Profiler samples on the main thread during hangs, which
is the main thread's busy time. "On CPU" is that busy time divided by the total hang time.

| Page | Load | Hangs over 100 ms | Total hang time | Longest | Main busy in hangs | On CPU |
|---|---|---|---|---|---|---|
| Today, before | 36–44 | 5 | 2.6 s | 767 ms | 366 ms | 14% |
| Today, after | 57–70 | 8 | 3.1 s | 1.8 s | 206 ms | 7% |
| System, before | 42–51 | 6 | 8.5 s | 4.2 s | 2,521 ms | 30% |
| System, after | 57–70 | 10 | 6.5 s | 2.5 s | 1,201 ms | 19% |
| Document, before | 42–51 | 9 | 10.7 s | 5.0 s | 2,836 ms | 26% |
| Document, after | 57–79 | 14 | 8.9 s | 1.7 s | 1,837 ms | 21% |

Main-thread busy time in hangs fell 44% on Today, 52% on System and 35% on the document page, even though the
machine was about half as busy again as in the before run. Total hang time and the longest hang also fell on
System and the document page. The number of hangs went up. The main thread now does less work in each stretch, but
at load 70 every stretch still waits hundreds of milliseconds for a CPU, and Instruments counts each wait as a hang.

## What is left on the main thread (after, all pages)

The busy time is now spread out, and no single Plumb view dominates it:

- SwiftUI's update cycle and AppKit Auto Layout (`NSISEngine`), with no Plumb frame below them.
- `DrillAnchorsKey.reduce`, a preference key merged on every update, at 66 ms on System.
- `ShellCommands.body`, the menu commands rebuilt on every update, at 35–57 ms. It is outside this ticket's scope
  (Commands/ShellCommands.swift).
- SF Symbol lookups in CoreUI (`namedVectorGlyph`) at about 50 ms.
- `ListHeaderLayout` at about 56 ms on the document page. That is now the measured cost of the header itself.
- `SystemsViewState.update` at 30 ms on System.

## Next

1. Re-record on a quiet machine (load under 10). The remaining busy time per page is 0.2–1.8 s across all hangs, so
   whether any single hang stays over 100 ms is decided mostly by CPU starvation, which this ticket cannot fix.
2. If hangs remain on a quiet machine, the next hotspots in order are: `ShellCommands.body` being rebuilt on every
   update (another session owns it), `DrillAnchorsKey` preference merging, and the Systems gallery update.
