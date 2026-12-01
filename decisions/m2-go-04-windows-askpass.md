### m2-go-04-windows-askpass · 2026-11-25 · M2-go · On Windows GIT_ASKPASS and SSH_ASKPASS point at the NUL device
Context: §10.2 sets both to /usr/bin/false, which Windows does not have; the card leaves the Windows value to this task.
Decision: `askpass = \\.\NUL` in runner_windows.go. git cannot start it, so its askpass call fails and, with GIT_TERMINAL_PROMPT=0, git gives up without prompting; ssh's askpass fails the same way. The variables stay set (never empty), so no inherited core.askPass or user askpass helper can run.
Why: A device path cannot be planted or shadowed by a file on PATH, needs no knowledge of where Git for Windows is installed (its usr\bin\false.exe moves between installs), and the runner never runs network commands anyway (allowlist).
Revisit if: Windows CI shows git printing an askpass error on a read-only command, or a fixed always-failing system binary turns out to exist on every supported Windows.
