# Telltale

Telltale collects boat telemetry (depth, heading, battery state and trim) and shows it on a helm display.

## Layout

- Sources/ holds the Swift and C modules: CanDecoder, EngineTrim, BLE, HelmUI and Config.
- tools/dashboard is the web dashboard for reviewing recorded trips.
- The [documentation index](docs/index.md) lists every guide, note and reference.

## Building

The Makefile has two targets, build and test.

## Requirements

The dashboard tooling is tested with Node 20.

## Documentation

- [Setup](SETUP.md)
- [Bench setup](docs/setup.md)
- [Architecture](docs/architecture-final-v2.md)
- [CAN gateway](docs/can-gateway.md)
- [Flashing](docs/flashing.md)
- [Telemetry pipeline](docs/telemetry-pipeline.md)
- [Operator guide](docs/operator-guide.md)
- [Dashboard](docs/dashboard.md)
- [Release process](docs/release-process.md)
- [Hardware support](docs/hardware-support.md)
- [Calibration](docs/calibration-guide.md)
- [Trim architecture](TRIM_ARCHITECTURE.md)
- [Implementation plan](IMPLEMENTATION_PLAN.md)

## Working notes

- [CAN decoder timeouts](docs/can-decoder-timeouts.md)
- [CI notes](docs/ci-notes.md)
- [Ledger design](LEDGER_DESIGN.md)
- [Trim tuning notes](docs/trim-tuning-notes.md)
- [Field test log](docs/field-test-log.md)
- [Data retention policy](docs/data-retention-policy.md)

## Agent files

- [CLAUDE.md](CLAUDE.md) guides Claude Code.
- [AGENTS.md](AGENTS.md) guides other coding agents.

## Decisions

- [ADR-0001](docs/decisions/0001-store-trip-logs-as-flat-files.md) flat files for trip logs, superseded.
- [ADR-0004](docs/decisions/0004-store-trip-logs-in-sqlite.md) SQLite for trip logs.
- [ADR-0007](docs/decisions/0007-use-redis-for-rate-limiting.md) Redis for rate limiting, rejected.
- [ADR-0012](docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md) Postgres for the fleet dashboard.

## Investigations

- [Live updates for the dashboard](docs/investigations/live-updates.md) compares polling, subscriptions and a hybrid.

## Reference

- [Fleet API reference](docs/reference/api.md)
- [Configuration keys](docs/reference/config-keys.md)
- [Gateway data flow](design/gateway-flow.md)

## Trim controller

- [Trim controller overview](TRIM.md)
- [Trim control reference](TRIM_CONTROL.md)

## Trim controller sources

- [Trim controller source notes](src/trim/README.md)

## Firmware reports

- [Firmware inventory](reports/FIRMWARE_INVENTORY.md)
- [Cross-check](reports/cross-check.md)
- [Engine identity](reports/ENGINE_IDENTITY.md)
- [Owner notes](reports/OWNER_NOTES.md)
- [Capture summary](reports/CAPTURE_SUMMARY.md)
- [Helm flash plan](reports/HELM_FLASH_PLAN.md)
- [Focus](FOCUS.md)

## CAN rates

- [CAN rates](docs/can/rates.md)
- [Gateway sampling notes](docs/bench/gateway-sampling.md)

## Bench field notes

- [Session 1](docs/field-notes/bench-session-1.md)
- [Session 2](docs/field-notes/bench-session-2.md)
- [Session 3](docs/field-notes/bench-session-3.md)
- [Operator checklist](docs/field-notes/operator-checklist.md)
