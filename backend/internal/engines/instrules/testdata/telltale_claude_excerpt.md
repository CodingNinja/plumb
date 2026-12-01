# Excerpts of a real CLAUDE.md

Copied line for line from the CLAUDE.md of a real repository (a firmware and CAN-bus project) that Plumb flagged with
34 false "points agents to a file that no longer exists" findings and one false conflict. Only the paragraphs that
produced findings are kept, so the test does not depend on that repository.

- The spec needs a base. `vendor` ranks above
  `strong` (owner, 2026-11-17), so a default build takes vendor messages in
  and stops on one with neither. Before committing a change under
  `spec/messages/`, run
  `workbench/.venv/bin/telltale gen py --participate binnacle --participate engine_gauge --out <scratch dir>`
  from the repository root: it must exit 0.

- **EVERY N2K PGN: check canboat first** (owner, 2026-11-25; widened to
  every PGN, not only unknown ones, 2026-11-26). Whenever an N2K PGN comes
  up (a capture decode, a spec entry written or reviewed, app code, an
  agent brief), read canboat before decoding by hand or writing anything.
  The canboat project (github.com/canboat/canboat, `docs/canboat.json` /
  `analyzer/pgns.json`) is the public NMEA 2000 PGN database. Read ALL of a
  PGN's entries and their lookup tables, not the first match: a proprietary
  PGN is usually a family chosen by a byte (PGN 130850 holds autopilot
  commands, follow-up, timer, siren, AIS and alarm forms, chosen by byte 5).

- **The spec cites the decompile, not an example's source.** The code under
  `examples/` is hacked-together bench tooling to learn from; it is not
  evidence and the spec must not describe its classes, functions or flags.
  A firmware-derived entry names the decompiled function it was read from
  and says what the firmware does. For the N2K display gateway the decompile
  is in the owner's analysis directory
  (`.truthifier/recovery/2026-11-16/vvl/`: read
  `DECOMPILE_SOURCE_OF_TRUTH.md`, use `exhaustive/merged` and
  `exhaustive/lookup_function.py`). Bus traffic logged while an example ran
  is a separate observation of the real devices, cited as such, and only for
  what the maker's devices sent or did.

Firmware (`capture/c6-sniffer/`) builds with ESP-IDF v6.1-beta1 and needs the
environment exports in `capture/c6-sniffer/README.md` ("Build"). The stock
`export.sh` does not work on this machine; do not try to fix it.

- Building a frame: what the Workbench sends must match the generated
  encoders and runtime byte for byte. Mirror `codegen/py_encode.py` and
  `codegen/py_runtime/`, cite them in the comment, and do not invent a
  second rule.

- Reading the engine report: listen to this group read-only and open no session
  (owner, 2026-11-18). `examples/canp/engine-report` (formerly
  `diag-faults`) does exactly that.

- Host tools drive it with
  `telltale_workbench.service` (`ServiceSpec`, `ServiceSession`).
  `examples/n2k/display-gateway/bridge.py` shows how to open the bridge
  directly.

- A CANable acknowledging frames (no true listen-only) is **a non-issue**
  (owner, 2026-11-26): listen-only is only a soft switch. Never
  write an empty line to an adapter (SAFE-2). `capture/README.md` has more.
  The Workbench never does; the old `capture.sh` and dashboard were deleted
  on 2026-11-10 (git history).
- Use `/dev/cu.*`, never `/dev/tty.*`, on macOS.
