# mp-05: standalone composition and the binary-level invariant tests

Context: plumbd -mode standalone had to serve real data (daemon.Open + service catalogue) behind the local door.

Decision:
- Standalone opens `daemon.Open` (with `daemon.Live`), registers each `-repo` (repeatable; `$PLUMB_REPOS` is an
  os.PathListSeparator list; any `-repo` flag replaces the environment list entirely, S32), then `service.Build` and
  `service.SessionConfig`. Demo mode never opens the store; `-repo` in demo mode is exit 2.
- Guards run before opening anything (exit 2, message names both paths): a repository containing the data dir, and a
  repository inside the data dir. The daemon's own ErrDataDirInRepo also maps to exit 2.
- Shutdown order: the server shuts down (sessions closed 4503), then the daemon closes (repositories, then stores).
- Start log (S50): mode, data dir, repos. Demo keeps its own start line.
- Invariant #6 git environment: the binary has no runner test hook, so the test puts a recording git wrapper in front
  through git discovery's login-shell step (SHELL stand-in that answers `command -v git`) and checks every recorded
  invocation. `git --version` (discovery's probe, outside any repository) is exempt and the test requires at least
  one repository invocation.
- Waits are 90 s deadlines returning early (the card said 30 s; the cold index on a loaded machine is slower).

Why: smallest composition that keeps modes as component selection (S25); testing the real binary is the only way to
prove #3 and #6 end to end.

Revisit if: a runner test hook is added (use it instead of the wrapper), or hosted mode needs a different composition.
