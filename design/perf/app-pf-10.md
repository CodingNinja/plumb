# pf-10: the Mac app's main thread opening a page

**Result:** this ticket fixed one hotspot: the mark key in the page header. It now takes 2–3% of the main thread's
time in hangs, down from 31–43%. On the document page, main-thread CPU time inside hangs fell by 80%. The "no hang
over 100 ms" line is **not met**. The hangs that remain come from SwiftUI and AppKit laying out the page itself, with
no Plumb code on the stack. They are long because the machine was overloaded and the main thread got a CPU for only
a quarter of the hang time. That is a different hotspot, in files outside this ticket's scope. It is written up
below as the next ticket.

## How it was measured

`tools/perf/app/trace.sh` (see tools/perf/app/README.md) launches the Debug app once per page and records 20 s with
Instruments' Hangs, os_signpost and Time Profiler. It runs against a plumbd from this checkout on a copy of the read
bench snapshot (fish-mfd), never the installed Plumb. The pages are Today, a System page (`web-src-weather`) and a
document (README, via `plumb://repo/<repo>/doc/<id>`). Summaries: `app-pf-10-before.json` and
`app-pf-10-after.json`. The traces (about 200 MB each) stay in `.build/perf/app/`.

The machine was shared with other agents throughout. Its load is shown with every number, because a hang's length
on a loaded machine is mostly time spent waiting for a CPU.

## Before (load 12–23 on 10 cores)

| Page | Hangs over 100 ms | Total hang time | Longest | Main-thread samples in hangs | of which MarkKeyBar | Main on CPU during hangs |
|---|---|---|---|---|---|---|
| Today | 3 | 0.66 s | 279 ms | 283 | 0 | 43% |
| System | 6 | 4.7 s | 3.4 s | 2,924 | 899 (31%) | 62% |
| Document | 14 | 17.7 s | 6.4 s | 14,070 | 6,018 (43%) | 80% |

The cause, from the Time Profiler: `ListHeader` (Components/CategoryBar.swift) wraps its row in a `ViewThatFits`.
Inside it, `MarkKeyBar` has its own `ViewThatFits` with five candidate rows of up to 17 marks, each with a tooltip.
Every AppKit size pass of the hosting view measured every candidate, and every entry looked its title and tooltip up
again with `String(localized:)`. That is an ICU and bundle lookup, so each pass did hundreds of them on the main
thread. Decoding and plumbd waits were not the cause: requests and decoding run off the main thread.

## The fix

- `PlumbMark` (MarkKey/PlumbMark.swift) resolves each mark's title, tooltip and key tooltip once and keeps them for
  the life of the process. The words depend only on the app's language, which is fixed while the app runs.
- `MarkKeyBar` uses the stored key tooltip instead of building it on every pass.
- Nothing on screen changed: the same words, tooltips, VoiceOver label and hint.

## After (load 42–51 on 10 cores: about twice as busy as before)

| Page | Hangs over 100 ms | Total hang time | Longest | Main-thread samples in hangs | of which MarkKeyBar | Main on CPU during hangs |
|---|---|---|---|---|---|---|
| Today (after3, load 36–44) | 5 | 2.6 s | 767 ms | 366 | 0 | 14% |
| System | 6 | 8.5 s | 4.2 s | 2,521 | 49 (2%) | 30% |
| Document | 9 | 10.7 s | 5.0 s | 2,836 | 71 (3%) | 26% |

An earlier after run at load 22–30 gave the same picture. On System: 8 hangs, longest 7.9 s, MarkKeyBar 40 of 2,462
samples. On the document: 6 hangs, longest 12.0 s, MarkKeyBar 60 of 2,295.

The first Today recording in this run was not valid. At load 45–50 the app spent most of its 20 s window still
loading its libraries (`dlopen` in about 16,000 of 30,600 main-thread samples), so the page never opened. Today was
re-recorded alone with a 40 s window (`after3`, the row above). On Today the mark key was never the cost. Its
main-thread work in hangs is much as before (366 samples, against 283), and it sits in `TodayDestination` and
`TodayScreenData`. Another session owns those files, so this ticket left them alone. The hangs are longer than before
because the main thread was running for only 14% of them.

Signposts (new in this ticket, so the before traces have none):

| Page | `page` (switch to first frame) | `request` p50 / max | `decode` p50 / max | Decodes on main |
|---|---|---|---|---|
| Today | 2.0 s | 55 ms / 2.6 s | 0.1 ms / 3 ms | 0 of 18 |
| System | 2.9 s | 63 ms / 1.8 s | 0.3 ms / 6 ms | 0 of 20 |
| Document | 3.5 s | 132 ms / 2.2 s | 0.3 ms / 20 ms | 0 of 23 |

## What is left: the next ticket

On the document page, `sample` (`after2-document.sample.txt`) splits the main thread's 20 s like this:

- about 2.4 s loading libraries at launch;
- about 8.4 s in SwiftUI's update cycle (`CA::Transaction::commit`), of which 7.3 s is layout (`sizeThatFits`);
- about 2 s idle.

The heaviest path runs from the window's `layoutIfNeeded`, through about 13 nested AppKit views, to the page's
`NSHostingView.layout`, then SwiftUI's `NavigationStackLayout` and the page's stacks. There are no Plumb frames on
it, and the Time Profiler shows the main thread running for only 26–30% of each hang. So the hangs come from layout
work that is large enough to starve when the machine is busy. On System, `SystemsViewState.rebuildAllCards`
(SystemCardContent, SystemsGalleryText) also shows up.

Suggested follow-up, one hotspot each:

1. **Page layout in the window.** Find what makes each AppKit layout pass lay out the whole page again. Check the
   `NSHostingView` sizing options in the window root, and look for non-lazy stacks on the document and Systems pages.
2. **Systems gallery.** `rebuildAllCards` on every update.

## Re-recording

See tools/perf/app/README.md. In short: build the Debug app into `.build/dd`, then
`swairm run --bg --name app-trace -- env APP_TRACE_PROFILE=1 APP_TRACE_SAMPLE=1 tools/perf/app/trace-gated.sh after`.
