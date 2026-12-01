# fp-23b: Sidebar activity footer says 'since 23 Oct', not 'Checking main 849h 21m'
Next step: task-submit
Status: done, submitted

## Done
- `IndexActivityPresenter.runningTime(since:now:)`: under a day keeps minutes and hours; a day or more reads 'since <day month>' (year only when not this year, locale aware).
- `ElapsedText` carries `spoken`, so the popover and footer VoiceOver say 'Running since 23 Oct' / 'Running 59 m' with the same words.
- Activity.xcstrings: `activity.since %@`, `activity.a11y.since %@`.
- Tests: IndexActivityElapsedTests (59 min, 23 h, 25 h, 849 h, 35 days, unknown start). `swift test --filter IndexActivity` green (41 tests).

## Not done
(none)

## Bounce a1/a2 fixed
- Live log line now uses `ElapsedText.liveLine` (runningTime), so it reads 'since <day>' past a day; VoiceOver reads 'Running since <day>' via the row label.
- Test: IndexActivityElapsedTests.liveLogLine.

## Follow-ups
(ideas outside this ticket: the PM turns the good ones into tickets)

## Gotchas (for whoever touches this next)
- The per-row log line ('text · 849h 21m', IndexActivityView duration of a live line) still shows hours past a day; out of this ticket's scope.

## Needs (files outside my scope, questions)

## How to verify

## Progress log
- 2026-11-28T06:24Z started
- 2026-11-28T06:32Z fp-23b: since-date after a day, tests green
- 2026-11-28T06:40Z fp-23b: bounce a1/a2 fixed (live log line + VoiceOver), test added
- 2026-11-28T06:38Z bounce a1/a2 fixed
- 2026-11-29T05:37Z fp-23b: liveLine test fixed (expected string doubled "since"); a1 check green: 42 tests
