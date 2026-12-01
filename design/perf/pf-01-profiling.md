# Profiling plumbd (pf-01)

## Request timing

Every op passes through `Catalogue.wrap` (`backend/internal/service/kit/wrap.go`), which now logs each finished op:

- Debug, message `service op`: `method`, `took`, `result_bytes`, `ok`.
- INFO, message `slow request`, same fields: any op that took more than 100 ms.

`result_bytes` is the size of the JSON result (-1 when the op failed or returned nothing). It is measured only when a
line is written, so a fast op with Debug off adds no allocation. To see every op, set `service.log_level` to debug.
Find slow ones with `grep 'slow request' ~/Library/Logs/Plumb/plumbd.log`.

## pprof

Off by default. Start plumbd with `PLUMB_PPROF=<absolute unix socket path>` and it serves `net/http/pprof` on that
socket only (mode 0600, never TCP; a value that is not an absolute path is refused with a log warning).

    PLUMB_PPROF=/tmp/plumb-pprof.sock plumbd ...
    go tool pprof -http=: 'http+unix:///tmp/plumb-pprof.sock/debug/pprof/profile?seconds=30'   # or:
    curl --unix-socket /tmp/plumb-pprof.sock 'http://x/debug/pprof/profile?seconds=30' -o cpu.pb.gz
    go tool pprof cpu.pb.gz

Also served: `/debug/pprof/heap`, `goroutine`, `trace`. Measure on a copy of the data dir under `.build/`, never the
installed plumbd's.
