# m7a-01: Launch options

**Context.** The shell is launched by hand, by UI tests and by screenshot runs with arguments in the `-Name value` form (BUILD_PROMPT §5). A bad argument must not crash the app.

**Decision.** `ShellLaunchOptions.parse(arguments:)` skips the executable, ignores unknown arguments (AppKit and Xcode add their own), lets a later repeat win, and never throws: a missing or bad value is dropped and listed in `issues` (argument, value, problem) for the host to log.
- `-PlumbSocket <path>`: plumbd's socket; nil means PlumbClient's standard path (the same argument m6b-27 reads).
- `-PlumbFixedClock <iso8601>`: `clock` becomes `FixedClock` (S14); otherwise `SystemClock`.
- `-PlumbOpenRoute <plumb:// url>`: kept as a URL (scheme must be `plumb`); m7a-04 parses it into a WindowRoute.
- `-PlumbSimulateQuickNav YES|NO` (also true/false/1/0, as UserDefaults reads booleans): honoured only in Debug builds (`#if DEBUG`); always false in Release.
A value that starts with `-` is treated as the next argument, so `-PlumbSocket -PlumbFixedClock x` reports a missing socket.

**Why.** Logging and continuing is how UserDefaults treats the argument domain; failing a launch over a typo would hide the real run.

**Revisit if** a path legitimately starts with `-`, or more options arrive (then consider a table of option specs).
