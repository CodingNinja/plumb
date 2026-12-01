# fp-57: who may talk to plumbd on the local socket

Date: 2026-11-30. Ticket fp-57 (audit-backend 2.6, AM1 §5.1 "Local socket").

## The rule

Every connection to `<data>/run/plumb.sock` passes two checks, in order:

1. **Same user** (unchanged): the peer's uid (LOCAL_PEERCRED on macOS, SO_PEERCRED on Linux) must be plumbd's.
   Another user is closed with 4403 "peer is not the daemon's user".
2. **Same developer** (new, macOS): plumbd reads the peer's audit token (`LOCAL_PEERTOKEN`), asks the Security
   framework for its code (`SecCodeCopyGuestWithAttributes` with `kSecGuestAttributeAudit`), checks it with
   `SecCodeCheckValidity`, and reads its Team Identifier and ad-hoc flag. Then (`server.SamePublisher`):
   - the peer must be **validly signed**;
   - when plumbd is signed with a Team Identifier, the peer must have **the same Team Identifier**; an ad-hoc or
     unsigned peer, or one from another team, fails. The app, `plumb`, `plumb-hook` and `plumb mcp` signed with the
     plumbd identity pass;
   - when plumbd itself is **ad-hoc or unsigned** (a development build), any validly signed peer passes, ad-hoc
     included. Dev builds are not signed by a team, so there is no team to compare; this is accepted on purpose and
     logged at start ("Plumb is a development build ... accepts any signed caller").
   - a peer whose signature can't be read (the process already exited, the token is unreadable) fails.

The verdict is cached per process, keyed by pid and pid version (from the audit token; it changes on every exec,
so a reused pid is checked again). The cache holds at most 256 processes.

## The setting

`server.peer_check` = `off` | `warn` | `strict`. Its environment override is `PLUMB_SETTING_SERVER_PEER_CHECK`
(the settings layer's naming). **Default for this release: `warn`.**

- `off`: only the same-user check runs. plumbd logs once that it isn't checking app signatures.
- `warn`: a caller that fails is still served; plumbd logs one plain line per process naming the caller's path:
  "A program that isn't signed by the same developer as Plumb connected; it's allowed for now (set
  server.peer_check to strict to refuse it)".
- `strict`: a caller that fails is refused.

**Where to set it.** The key is in the service settings schema (`backend/internal/core/settings/schema.go`,
`server.peer_check`, default `warn`). `cmd/plumbd` resolves it at start (`cmd/plumbd/peercheck.go`) from, lowest
first: the stored value in `<data>/settings.json` (`{"service": {"server.peer_check": "strict"}}`), the environment
`PLUMB_SETTING_SERVER_PEER_CHECK`, a `-setting server.peer_check=strict` flag, then the organisation `policy.json`.
It passes the result as `server.Config.PeerMode`. A change takes effect when plumbd restarts. A value that is not
off, warn or strict is ignored and the next lower layer wins.

## What a refused client sees

In strict mode the WebSocket closes with code 4403 and the reason **"Plumb only talks to apps signed by the same
developer"**. plumbd logs "Plumb refused a program that isn't signed by the same developer" with the caller's path
and pid.

Example: strict mode, a Python script run by the same user connects: its interpreter is not signed by plumbd's team,
so it gets that sentence and the connection closes.

## Builds without the Security framework

The check needs cgo on macOS. A `CGO_ENABLED=0` build, Linux, and Windows keep today's uid check (Windows: the
socket ACL) and log once: "This build of Plumb can't check app signatures, so it only checks that callers run as
you". Tests inject a fake `server.CodeVerifier`, so `go test ./...` never needs a signing identity.

Not in scope: signing the release (fp-62), the iOS companion transport.
