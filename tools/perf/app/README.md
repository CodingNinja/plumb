# Mac app performance traces (pf-10)

These tools record what the Mac app's main thread does while it opens a page. They run against a plumbd built from
this checkout, on a copy of a real data directory, and never touch the installed Plumb, its plumbd or
`~/Library/Application Support/Plumb`. Results live in `design/perf/app-pf-10.md` and `design/perf/app-pf-10-*.json`.

## What gets recorded

`trace.sh <label>` launches the Debug app three times: Today, a System page (`plumb://repo/<repo>/system/<id>`) and
a document (`plumb://repo/<repo>/doc/<id>`). Each launch is recorded for 20 s with Instruments' Hangs, os_signpost
and Points of Interest instruments, plus the Time Profiler when `APP_TRACE_PROFILE=1`. It writes
`.build/perf/app/<label>-<page>.trace` and `.build/perf/app/<label>.json`. Each trace is about 200 MB, so traces stay
in `.build` and only the JSON summaries are committed.

The app emits these signposts, which Instruments' os_signpost instrument shows in order for each page open:

| Subsystem / category | Name | What it covers |
|---|---|---|
| `app.plumb.shell` / `pages` | `page` | From the window switching page to the next main run-loop turn, after the first frame of the new page |
| `app.plumb.client` / `requests` | `request` | One plumb.v1 request, from writing the frame to the decoded result (message: the method) |
| `app.plumb.client` / `requests` | `response` (event) | The daemon's answer arrived (message: its size) |
| `app.plumb.client` / `requests` | `decode` | Decoding the answer into Swift values (runs in the session actor, off the main thread) |

`summarize.py` prints, for each page, every main-thread hang over 100 ms, the signpost counts, p50 and max, and
(with the Time Profiler) the heaviest app frames on the main thread during the hangs. That last part shows where to
look for the cause.

## Re-recording

```sh
# 1. Debug app into .build/dd (about 20 minutes on a busy machine)
make gen
xcodebuild -project clients/apple/Plumb.xcodeproj -scheme Plumb -configuration Debug \
  -destination 'platform=macOS,arch=arm64' -derivedDataPath .build/dd CODE_SIGN_IDENTITY=- build
# 2. plumbd into .build/perf/bin/plumbd and the read bench's snapshot into .build/perf/snapshot
#    (design/perf/README.md, read bench)
# 3. record; ui-screen.sh waits until nobody is using the Mac, because the app puts a window on screen
swairm run --bg --name app-trace -- env APP_TRACE_PROFILE=1 tools/perf/app/trace-gated.sh after
python3 tools/perf/app/summarize.py --label after .build/perf/app/after-{today,system,document}.trace
```

Set `APP_TRACE_REPO`, `APP_TRACE_SYSTEM` and `APP_TRACE_DOC` to trace another repository, System page or document,
and `APP_TRACE_SECONDS` to hold each page longer.

## HeaderBench

`HeaderBench/` times one size pass of the Documents list header, with its mark key, off screen:
`swift build -c release` there, then `.build/release/HeaderBench [passes] [width]`. It is a quick local check of the
header's layout cost. It replaces its root view on every pass, so most of its time is SwiftUI rebuilding the view
graph, and its wall-clock numbers swing widely with machine load. Use it on a quiet machine, and treat the app traces
as the real before and after.
