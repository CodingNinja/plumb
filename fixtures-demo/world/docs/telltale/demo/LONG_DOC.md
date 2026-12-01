---
title: Long document
demo_fixture: true
demo_note: Built deterministically from telltale sections for Plumb's demo. Not a document of the telltale repository.
type: other
tags: [demo, long, fixture]
status: active
---

# Long document (demo fixture)

Every part below repeats a section of a telltale document, so the reader has thousands of lines to lay out.

## Part 1.1 · AGENTS.md

Source: AGENTS.md

### AGENTS.md

Instructions for coding agents working in telltale.

#### Commands

- Run `make lint` before committing.
- Run `make test` to run the Swift tests.

#### Code style

- Indent with four spaces.
- Keep lines under 100 columns.
- Prefer early returns over nested conditionals.
- Name types in UpperCamelCase and members in lowerCamelCase.
- Write a doc comment for every public declaration.
- Avoid abbreviations except common ones such as id and url.
- Keep functions short enough to read without scrolling.
- Order imports alphabetically.

## Part 1.2 · CLAUDE.md

Source: CLAUDE.md

### CLAUDE.md

Guidance for Claude Code when working in telltale.

#### Commands

- Build the Swift modules with `make build`.
- Run the dashboard tests with `npm test`.

#### Layout

- Authentication lives in `src/legacy/auth.ts`; read it before changing login.
- Tests live in /spec.

#### Code style

- Indent with four spaces.
- Keep lines under 120 columns.
- Prefer early returns over nested conditionals.
- Name types in UpperCamelCase and functions in lowerCamelCase.
- Write a doc comment for every public declaration.
- Avoid abbreviations in identifiers.
- Keep functions short enough to read without scrolling.
- Order imports alphabetically.

#### State management

- Use Observation; Combine is banned.

#### Data

- Use SQLite only; the project has no other database.

#### Database changes

- Never add database migrations without asking first.

## Part 1.3 · FOCUS.md

Source: FOCUS.md

### Focus

What we are working out right now on the helm side.

#### Items

- UNKNOWN: binnacle MCU
- [INFERRED] The uxdbwabr image is the nearest relative of the owner's binnacle, so our binnacle is S12X by proxy.
- Keep the bench supply off until the programming cable is seated.

## Part 1.4 · GATEWAY_ANALYSIS.md

Source: GATEWAY_ANALYSIS.md

### Gateway behaviour under load

#### 2026-10-12 10:04

Looked at gateway behaviour under load in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 1.5 · IMPLEMENTATION_PLAN.md

Source: IMPLEMENTATION_PLAN.md

### Implementation plan

Telemetry rewrite, in order.

#### Tasks

- [x] Task 1: define the frame schema
- [x] Task 2: write the gateway skeleton
- [x] Task 3: add the CAN adapter
- [x] Task 4: decode the speed signals
- [x] Task 5: decode the engine signals
- [x] Task 6: add the queue between stages
- [x] Task 7: persist decoded frames
- [x] Task 8: add the replay command
- [x] Task 9: build the first dashboard panel
- [x] Task 10: add the alarm panel
- [x] Task 11: add the settings page
- [x] Task 12: cover the decoder with tests
- [x] Task 13: cover the queue with tests
- [x] Task 14: write the operator guide
- [x] Task 15: profile the gateway
- [x] Task 16: reduce the memory footprint
- [x] Task 17: add the export command
- [x] Task 18: document the wire format
- [x] Task 19: review the failure modes
- [ ] Task 20: tag the first release

## Part 1.6 · LATENCY_ANALYSIS.md

Source: LATENCY_ANALYSIS.md

### End to end latency

#### 2026-10-12 10:04

Looked at end to end latency in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 1.7 · LEDGER_DESIGN.md

Source: LEDGER_DESIGN.md

### Ledger design

The ledger keeps what a person decided about a document, apart from the index that can be rebuilt at any time.

#### Goals

- Judgments survive a rebuild of the index.
- Judgments never leave the machine.

#### Keys

A judgment is keyed to the document it was made about. The document id comes from the commit that first added
the file on the default branch, so a document that exists only on a branch gets an id from the branch instead.
Every judgment also stores an anchor: the path, the content id and a short signature of the text as it looked
when the judgment was made.

#### Migration

The ledger schema is versioned. A migration runs inside one transaction, writes a backup first and refuses to
start when the backup cannot be written.

## Part 1.8 · README.md

Source: README.md

### Telltale

Telltale collects boat telemetry (depth, heading, battery state and trim) and shows it on a helm display.

#### Layout

- Sources/ holds the Swift and C modules: CanDecoder, EngineTrim, BLE, HelmUI and Config.
- tools/dashboard is the web dashboard for reviewing recorded trips.
- The documentation index lists every guide, note and reference.

#### Building

The Makefile has two targets, build and test.

#### Requirements

The dashboard tooling is tested with Node 20.

#### Documentation

- Setup
- Bench setup
- Architecture
- CAN gateway
- Flashing
- Telemetry pipeline
- Operator guide
- Dashboard
- Release process
- Hardware support
- Calibration
- Trim architecture
- Implementation plan

#### Working notes

- CAN decoder timeouts
- CI notes
- Ledger design
- Trim tuning notes
- Field test log
- Data retention policy

#### Agent files

- CLAUDE.md guides Claude Code.
- AGENTS.md guides other coding agents.

#### Decisions

- ADR-0001 flat files for trip logs, superseded.
- ADR-0004 SQLite for trip logs.
- ADR-0007 Redis for rate limiting, rejected.
- ADR-0012 Postgres for the fleet dashboard.

#### Investigations

- Live updates for the dashboard compares polling, subscriptions and a hybrid.

#### Reference

- Fleet API reference
- Configuration keys
- Gateway data flow

#### Trim controller

- Trim controller overview
- Trim control reference

#### Trim controller sources

- Trim controller source notes

#### Firmware reports

- Firmware inventory
- Cross-check
- Engine identity
- Owner notes
- Capture summary
- Helm flash plan
- Focus

#### CAN rates

- CAN rates
- Gateway sampling notes

#### Bench field notes

- Session 1
- Session 2
- Session 3
- Operator checklist

## Part 1.9 · SAMPLING_ANALYSIS.md

Source: SAMPLING_ANALYSIS.md

### Sampling schedule

#### 2026-10-12 10:04

Looked at sampling schedule in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 1.10 · SESSION_SUMMARY_FLASH_TOOLING.md

Source: SESSION_SUMMARY_FLASH_TOOLING.md

### Flash tooling

#### 2026-10-12 10:04

Looked at flash tooling in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 1.11 · SESSION_SUMMARY_PACKET_PARSING.md

Source: SESSION_SUMMARY_PACKET_PARSING.md

### Packet parsing

#### 2026-10-12 10:04

Looked at packet parsing in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 1.12 · SETUP.md

Source: SETUP.md

### Setup

Install Node 18 and then run the install step for the dashboard tooling.

```sh
npm install
```

Start the dashboard with `npm run dev` once the install has finished.

## Part 1.13 · TRIM.md

Source: TRIM.md

### Trim controller

The trim controller in `Sources/EngineTrim/` keeps the outboard trim angle inside safe limits.

#### Behaviour notes

- The limits module clamps the commanded angle to the configured range.
- Sensor readings pass through a filter before the controller sees them.
- The actuator module drives the trim motor in small steps.
- Calibration stores the zero position of the trim sensor.
- Calibration refreshes the stored zero after a sensor swap.
- Diagnostics report sensor and actuator faults to the helm.
- The governor coordinates the modules once per control tick.

## Part 1.14 · TRIM_ARCHITECTURE.md

Source: TRIM_ARCHITECTURE.md

### Trim the gateway footprint

#### Part 1

Packet router lease warning gauge skew session preset skew batch alarm report. Limit gap health cursor preset median decoder packet token field header schema. Policy chunk profile check handle token controller metric checksum status limit stage. Table checksum switch warning stream burst heap policy override link router cursor. Window stream handle scale sample drift filter index peak queue metric gateway.

#### Part 2

Rule default archive stage median archive gauge commit bootloader sample capture gauge. Rule import average burst median default flush policy page session channel bus. Index commit lock override average node capture config controller cache gateway field. Lock token driver memory memory controller payload drift image block block bridge. Handle clock override timeout frame page stream threshold override average peak offset.

#### Part 3

Bridge counter rule decoder channel rule metric config rule firmware gap report. Filter adapter timeout config controller alarm offset node channel display header firmware. Burst sample consumer controller import journal mapping status adapter commit cache signal. Packet default spike override export display window preset channel packet scale lease. Token spike adapter preset gap handle policy gap payload drift lock switch.

#### Part 4

Trace check router consumer image display header cache trace gauge driver stream. Commit node spike default peak bridge check export burst flush router pipeline. Ring payload archive display warning trace payload segment stack session bridge consumer. Gateway archive scale queue health rule stream limit peak pipeline segment scale. Page clock skew lease status alarm default segment range header header packet.

#### Part 5

Metric skew switch bus counter jitter schema session image chunk replay payload. Gap buffer median rate timeout override counter retry health rule limit lease. Report lock trace mapping segment metric scale burst packet buffer heap check. Jitter handle clock header config archive decoder latency archive archive record segment. Token decoder switch counter header replay lease window import clock export display.

See also the plan.

## Part 1.15 · TRIM_CONTROL.md

Source: TRIM_CONTROL.md

### Trim control reference

This page lists the modules that make up the trim control loop. See TRIM.md for the overview.

- `Sources/EngineTrim/TrimGovernor.swift` coordinates the loop.
- `Sources/EngineTrim/TrimLimits.swift` holds the angle limits.
- `Sources/EngineTrim/TrimFilter.swift` smooths the sensor input.
- `Sources/EngineTrim/TrimActuator.swift` drives the motor.
- `Sources/EngineTrim/TrimCalibration.swift` stores the zero position.

## Part 1.16 · TRIM_PLAN_V2.md

Source: TRIM_PLAN_V2.md

### Trim plan for the gateway footprint

#### Part 1

Packet router lease warning gauge skew session preset skew batch alarm report. Limit gap ratchet cursor preset median decoder packet token field header gimbal. Policy chunk profile check handle token controller metric sprocket status limit stage. Table checksum switch warning stream manifold heap policy override link router cursor. Window stream piston scale sample drift filter index peak queue metric flywheel.

#### Part 2

Rule default archive stage median archive gauge commit axle sample capture gauge. Rule import average burst median bellows flush policy page session channel bus. Index commit caliper override average node capture config controller cache gateway damper. Lock token driver memory memory controller payload drift image block block bridge. Handle clock override timeout frame page stream threshold override average peak offset.

#### Part 3

Bridge counter rule decoder channel rule metric config rule firmware gap report. Filter adapter timeout config controller alarm offset node channel display header firmware. Burst sample consumer controller import journal mapping status adapter commit cache signal. Packet default spike override export display window preset channel packet scale lease. Token spike adapter preset gap handle policy gap payload drift lock switch.

#### Part 4

Trace check router consumer image display header cache trace gauge driver stream. Commit node spike default peak bridge check export burst flush router pipeline. Ring payload archive display warning trace payload segment stack session bridge consumer. Gateway archive scale queue health rule stream limit peak pipeline segment scale. Page clock skew lease status alarm default segment range header header packet.

#### Part 5

Metric skew switch bus counter jitter schema session image chunk replay payload. Gap buffer median rate timeout override counter retry health rule limit lease. Report lock trace mapping segment metric scale burst packet buffer heap check. Jitter handle clock header config archive decoder latency archive archive record segment. Token decoder switch counter header replay lease window import clock export display.

## Part 1.17 · gateway-flow.md

Source: design/gateway-flow.md

### Gateway data flow

The diagram shows how readings travel from the boat to the helm display.

```mermaid
flowchart LR
    Sensors --> Gateway
    Gateway --> TrimGovernor
    Gateway --> LinkSession
    TrimGovernor --> HelmDisplay
```

## Part 1.18 · architecture-final-v2.md

Source: docs/architecture-final-v2.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This version
supersedes the final revision and describes the code as it is today.

#### Gateway

The gateway forwards accepted frames to the pipeline through a bounded ring and reports link health to the
operator guide.

#### Pipeline

The pipeline keeps one queue per stage, stores decoded frames for the dashboard and exposes replay.

## Part 1.19 · architecture-final.md

Source: docs/architecture-final.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This is the final
revision after the review; it supersedes the new draft.

#### Gateway

The gateway forwards accepted frames to the pipeline through a bounded ring.

#### Pipeline

The pipeline keeps one queue per stage and stores decoded frames for the dashboard.

## Part 1.20 · architecture-new.md

Source: docs/architecture-new.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This revision
replaces the first draft.

#### Gateway

The gateway decodes raw frames with parse_packet_v1() before it forwards them.

#### Pipeline

The pipeline keeps one queue per stage and stores decoded frames for the dashboard.

## Part 1.21 · architecture.md

Source: docs/architecture.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard.

#### Gateway

The gateway runs in `src/gateway/engine_gateway.cpp` and forwards every accepted frame to the pipeline.

#### Pipeline

The pipeline decodes frames and stores them for the dashboard.

## Part 1.22 · gateway-sampling.md

Source: docs/bench/gateway-sampling.md

### Gateway sampling notes

Notes from the bench about the sampling schedule.

#### Engine speed

The gateway samples CAN id 0x1F201 at 20 Hz.
The bench rig replays the same frames from a capture.

## Part 1.23 · calibration-guide.md

Source: docs/calibration-guide.md

### Sensor calibration

Calibration step 1 now runs from the dashboard and records itself in the rig log.
Calibration step 2 now runs from the dashboard and records itself in the rig log.
Calibration step 3 now runs from the dashboard and records itself in the rig log.
Calibration step 4 now runs from the dashboard and records itself in the rig log.
Calibration step 5 now runs from the dashboard and records itself in the rig log.
Calibration step 6 now runs from the dashboard and records itself in the rig log.
Calibration step 7 now runs from the dashboard and records itself in the rig log.
Calibration step 8 now runs from the dashboard and records itself in the rig log.
Calibration step 9 of the old procedure uses the manual jig and a paper log.
Calibration step 10 of the old procedure uses the manual jig and a paper log.

## Part 1.24 · can-decoder-timeouts.md

Source: docs/can-decoder-timeouts.md

### CAN decoder timeouts

The CAN decoder assembles multi-frame messages from the bus and hands complete messages to the trim governor.

#### Frame assembly

Frame assembly: timeout 100 ms per frame. A partial frame is dropped when the timeout expires, and the drop is
counted in the bus health statistics.

#### Retries

A dropped frame is never requested again. The sender repeats every message at 10 Hz, so the next copy arrives
within one period.

## Part 1.25 · can-gateway.md

Source: docs/can-gateway.md

### CAN gateway

The gateway bridges the vehicle CAN bus to the telemetry pipeline. This guide covers the frame filters and
the sampling rate.

#### Sampling rate

The gateway samples the bus on a fixed schedule and drops frames that arrive between two samples.

Frames are decoded with parse_packet_v1() before they are filtered.

For the big picture see the architecture overview.

## Part 1.26 · rates.md

Source: docs/can/rates.md

### CAN rates

Reference rates for the frames the gateway forwards.

#### Engine speed

The gateway samples CAN id 0x1F201 at 10 Hz.
The decoder keeps the newest sample and drops the rest.

## Part 1.27 · ci-notes.md

Source: docs/ci-notes.md

### CI notes

Every push builds the Swift package and runs the unit tests on a macOS runner.

#### Caches

The Swift build cache is keyed by the lockfile and is dropped weekly.

#### Nightly bench job

A nightly job replays the recorded trips from the bench against the current build and posts the summary to the
team channel.

## Part 1.28 · dashboard.md

Source: docs/dashboard.md

### Dashboard

The dashboard shows live signals from the vehicle and replays recorded sessions.

#### Panels

Each panel plots one signal group and can be rearranged by dragging its title bar.

#### Calibrating the sensor offsets

Before the first run of the day, hold the rig at rest and record ten seconds of every channel. Average each
channel, write the result into the offset table and restart the decoder so that the new offsets apply. If a
channel moves by more than the tolerance between two calibrations, check the connector before you trust the
reading, and note the change in the rig log.

For the big picture see the architecture overview.

## Part 1.29 · data-retention-policy.md

Source: docs/data-retention-policy.md

### Data retention policy

How long Telltale keeps what it records, and who may delete it.

#### Trips

Recorded trips are kept for one year on the device and are deleted oldest first when storage runs low.

#### Diagnostics

Diagnostic bundles are kept for 30 days and are never uploaded without the owner confirming each upload.

## Part 1.30 · 0001-store-trip-logs-as-flat-files.md

Source: docs/decisions/0001-store-trip-logs-as-flat-files.md

### ADR-0001: Store trip logs as flat files

Status: Superseded by ADR-0004

#### Context

The first telemetry recorder writes one trip per day. The data is small and one process reads it.

#### Decision

Trip logs are stored as flat CSV files in the logs folder, one file per trip.

#### Consequences

- No database to install on the boat.
- Queries across trips read every file.

## Part 1.31 · 0004-store-trip-logs-in-sqlite.md

Source: docs/decisions/0004-store-trip-logs-in-sqlite.md

### ADR-0004: Store trip logs in SQLite

Status: Accepted

Supersedes ADR-0001.

#### Context

Queries across trips over flat files became slow once the logs folder held a few hundred trips.

#### Decision

Trip logs are stored in a single SQLite database file on the device.

#### Consequences

- One file to back up.
- Queries across trips use SQL.

## Part 1.32 · 0007-use-redis-for-rate-limiting.md

Source: docs/decisions/0007-use-redis-for-rate-limiting.md

### ADR-0007: Use Redis for rate limiting

Status: Rejected

#### Context

The fleet API needs per-device rate limiting. It runs on a single box, and the team has no budget for operating more services.

#### Options

- Redis through the ioredis client. Rejected: single-box deploy, no ops budget.
- A hosted rate-limit service. Rejected: it adds a network call to every request.
- A counter table in SQLite. Chosen: it reuses the database from ADR-0004.

#### Decision

Redis is rejected. Rate limits live in a SQLite counter table.

## Part 1.33 · 0012-use-postgres-for-the-fleet-dashboard.md

Source: docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md

### ADR-0012: Use Postgres for the fleet dashboard

Status: Accepted

#### Context

The fleet dashboard serves many users and needs concurrent writers, because several boats upload at once. SQLite from ADR-0004 stays on the device for trip logs, and the rate limit table from ADR-0007 is unchanged.

#### Options

- Postgres. Chosen: it accepts many writers at once.
- One SQLite file per fleet. Rejected: a single writer cannot keep up with the uploads.

#### Decision

The fleet dashboard stores its data in Postgres.

## Part 1.34 · bench-aft-halyard.md

Source: docs/design-notes/bench-aft-halyard.md

### Bench aft halyard

The telemetry stack treats the windlass as a salt source and records every reading. Readings from the display are scaled once and stored with the time they were taken. Changes to the shunt are described in the release notes for the maintenance work. The winch is calibrated at the start of the season and again after any repair. The team keeps the ballast and logbook settings in version control.

#### Details

Each beacon on the boat has a quiet ballast that the crew checks at the dock. The dial is calibrated at the start of the season and again after any repair. Changes to the switch are described in the release notes for the sensors work. The display pages describe how the manifold fits into the wider system.

The telemetry stack treats the propeller as a slow source and records every reading. Operators compare the wind against the buoy before each outing. Questions about the display go to the person who owns alerts.

#### Related

- Documentation index
- Power stable pump
- Testing coastal beacon

## Part 1.35 · calibration-rapid-hull.md

Source: docs/design-notes/calibration-rapid-hull.md

### Calibration rapid hull

Each switch on the boat has a coastal tank that the crew checks at the dock. Operators compare the relay against the alternator before each outing. The narrow display is covered again in the units review.

#### Details

The layered alternator feeds readings from the rudder into the logging loop. Readings from the relay are scaled once and stored with the time they were taken. A fixed filter sits between the trimtab and the switch to keep the display calm. The team keeps the harness and switch settings in version control.

#### Related

- Documentation index
- Onboarding granular wind
- Alerts tidal halyard

## Part 1.36 · display-primary-swell.md

Source: docs/design-notes/display-primary-swell.md

### Display primary swell

Each halyard on the boat has a aft fuse that the crew checks at the dock. A plain filter sits between the beacon and the sensor to keep the display calm. The dial is calibrated at the start of the season and again after any repair. The plotter is calibrated at the start of the season and again after any repair. The wiring pages describe how the valve fits into the wider system.

#### Details

Each valve on the boat has a portside mast that the crew checks at the dock. The dial is calibrated at the start of the season and again after any repair. Readings from the gauge are scaled once and stored with the time they were taken. Readings from the hull are scaled once and stored with the time they were taken. The team keeps the halyard and depth settings in version control.

Each hull on the boat has a broad voltage that the crew checks at the dock. Operators compare the halyard against the throttle before each outing. The calibration pages describe how the logbook fits into the wider system.

#### Related

- Documentation index
- Release layered gauge
- Naming narrow logbook
- Sailing portside pump

## Part 1.37 · logging-steady-harness.md

Source: docs/design-notes/logging-steady-harness.md

### Logging steady harness

The crew keeps the hull and the keel in the same smooth group. Operators compare the harness against the plotter before each outing. The granular alternator is covered again in the power review.

#### Details

The crew keeps the depth and the beacon in the same compact group. The spare switch reports its state to the dashboard whenever the display changes. The project records the compass next to the gauge so that both can be reviewed together. The team keeps the relay and display settings in version control.

The crew keeps the antenna and the swell in the same central group. A ordered filter sits between the wind and the gauge to keep the display calm. Changes to the current are described in the release notes for the onboarding work. Questions about the rudder go to the person who owns maintenance.

#### Related

- Documentation index
- Review calm sensor
- Units fixed winch

## Part 1.38 · maintenance-smooth-depth.md

Source: docs/design-notes/maintenance-smooth-depth.md

### Maintenance smooth depth

The crew keeps the dial and the fuse in the same forward group. The coastal windlass reports its state to the dashboard whenever the compass changes. Readings from the antenna are scaled once and stored with the time they were taken. The battery is calibrated at the start of the season and again after any repair. The team keeps the manifold and tank settings in version control.

#### Details

The crew keeps the propeller and the display in the same stable group. The quiet halyard reports its state to the dashboard whenever the relay changes. Operators compare the ballast against the compass before each outing. A coastal filter sits between the pump and the tachometer to keep the display calm. The plain wind is covered again in the layout review.

The crew keeps the relay and the mast in the same starboard group. Changes to the windlass are described in the release notes for the storage work. Changes to the logbook are described in the release notes for the release work. The project records the gauge next to the heading so that both can be reviewed together. The team keeps the antenna and battery settings in version control.

#### Related

- Documentation index
- Logging coarse dial
- Sailing compact mast

## Part 1.39 · onboarding-granular-wind.md

Source: docs/design-notes/onboarding-granular-wind.md

### Onboarding granular wind

The telemetry stack treats the logbook as a portside source and records every reading. Changes to the swell are described in the release notes for the units work. The coarse rudder is covered again in the sensors review.

#### Details

The primary windlass feeds readings from the alternator into the logging loop. Operators compare the ballast against the relay before each outing. The primary antenna is covered again in the naming review.

#### Related

- Documentation index
- Storage wet pump

## Part 1.40 · power-stable-pump.md

Source: docs/design-notes/power-stable-pump.md

### Power stable pump

The telemetry stack treats the throttle as a steady source and records every reading. Changes to the keel are described in the release notes for the display work. The wiring pages describe how the bilge fits into the wider system.

#### Details

Each voltage on the boat has a central windlass that the crew checks at the dock. Operators compare the tachometer against the swell before each outing. A brisk filter sits between the sensor and the compass to keep the display calm. The maintenance pages describe how the shunt fits into the wider system.

A outer sensor sits beside the tachometer and reports on a fixed schedule. A brisk filter sits between the rudder and the voltage to keep the display calm. Questions about the compass go to the person who owns alerts.

#### Related

- Documentation index
- Sailing granular valve

## Part 1.41 · release-layered-gauge.md

Source: docs/design-notes/release-layered-gauge.md

### Release layered gauge

Each ballast on the boat has a spare dial that the crew checks at the dock. The project records the buoy next to the keel so that both can be reviewed together. Operators compare the keel against the logbook before each outing. A portside filter sits between the heading and the mast to keep the display calm. Questions about the logbook go to the person who owns calibration.

#### Details

The crew keeps the logbook and the heading in the same wet group. The project records the heading next to the tachometer so that both can be reviewed together. The release pages describe how the propeller fits into the wider system.

The coastal alternator feeds readings from the heading into the logging loop. Readings from the mast are scaled once and stored with the time they were taken. Questions about the display go to the person who owns power.

#### Related

- Documentation index
- Testing rapid battery

## Part 1.42 · release-rapid-compass.md

Source: docs/design-notes/release-rapid-compass.md

### Release rapid compass

The telemetry stack treats the keel as a aft source and records every reading. A outer filter sits between the manifold and the tachometer to keep the display calm. Changes to the logbook are described in the release notes for the display work. The testing pages describe how the keel fits into the wider system.

#### Details

The crew keeps the voltage and the fuse in the same broad group. The project records the harness next to the tachometer so that both can be reviewed together. The team keeps the heading and hull settings in version control.

A broad hull sits beside the dial and reports on a fixed schedule. The project records the winch next to the voltage so that both can be reviewed together. Changes to the gauge are described in the release notes for the onboarding work. Changes to the logbook are described in the release notes for the bench work. The maintenance pages describe how the rudder fits into the wider system.

#### Related

- Documentation index
- Storage central wind

## Part 1.43 · review-slow-tachometer.md

Source: docs/design-notes/review-slow-tachometer.md

### Review slow tachometer

Each swell on the boat has a outer tank that the crew checks at the dock. Changes to the compass are described in the release notes for the onboarding work. A steady filter sits between the compass and the swell to keep the display calm. The team keeps the beacon and battery settings in version control.

#### Details

Each voltage on the boat has a fixed tank that the crew checks at the dock. A quiet filter sits between the propeller and the switch to keep the display calm. A bright filter sits between the trimtab and the manifold to keep the display calm. A primary filter sits between the windlass and the voltage to keep the display calm. The brisk ballast is covered again in the alerts review.

#### Related

- Documentation index
- Review portside dial

## Part 1.44 · sailing-rapid-propeller.md

Source: docs/design-notes/sailing-rapid-propeller.md

### Sailing rapid propeller

The compact dial feeds readings from the rudder into the logging loop. A coastal filter sits between the windlass and the windlass to keep the display calm. A aft filter sits between the plotter and the antenna to keep the display calm. The starboard shunt reports its state to the dashboard whenever the valve changes. The narrow alternator is covered again in the naming review.

#### Details

The telemetry stack treats the windlass as a bright source and records every reading. The project records the wind next to the switch so that both can be reviewed together. The keel is calibrated at the start of the season and again after any repair. The power pages describe how the logbook fits into the wider system.

The tidal logbook feeds readings from the halyard into the logging loop. The project records the propeller next to the logbook so that both can be reviewed together. The team keeps the relay and compass settings in version control.

#### Related

- Documentation index
- Release rapid compass
- Bench ordered buoy
- Logging narrow manifold

## Part 1.45 · sensors-layered-logbook.md

Source: docs/design-notes/sensors-layered-logbook.md

### Sensors layered logbook

A aft winch sits beside the swell and reports on a fixed schedule. The forward mast reports its state to the dashboard whenever the logbook changes. The team keeps the manifold and propeller settings in version control.

#### Details

The telemetry stack treats the dial as a aft source and records every reading. The coarse swell reports its state to the dashboard whenever the winch changes. The display pages describe how the antenna fits into the wider system.

#### Related

- Documentation index
- Testing bright bilge
- Sailing broad propeller
- Storage ordered hull

## Part 1.46 · storage-coarse-rudder.md

Source: docs/design-notes/storage-coarse-rudder.md

### Storage coarse rudder

The telemetry stack treats the manifold as a calm source and records every reading. The project records the heading next to the manifold so that both can be reviewed together. Readings from the harness are scaled once and stored with the time they were taken. The team keeps the sensor and relay settings in version control.

#### Details

The crew keeps the tank and the propeller in the same starboard group. A narrow filter sits between the current and the rudder to keep the display calm. The team keeps the throttle and manifold settings in version control.

The crew keeps the shunt and the antenna in the same plain group. Operators compare the pump against the relay before each outing. The wet trimtab reports its state to the dashboard whenever the current changes. Questions about the buoy go to the person who owns power.

#### Related

- Documentation index
- Review inner wind

## Part 1.47 · testing-bright-bilge.md

Source: docs/design-notes/testing-bright-bilge.md

### Testing bright bilge

The crew keeps the rudder and the beacon in the same layered group. The ballast is calibrated at the start of the season and again after any repair. The sensors pages describe how the depth fits into the wider system.

#### Details

The narrow beacon feeds readings from the trimtab into the logging loop. A rapid filter sits between the pump and the wind to keep the display calm. The inner manifold is covered again in the onboarding review.

#### Related

- Documentation index
- Units rapid logbook
- Calibration portside voltage

## Part 1.48 · testing-forward-mast.md

Source: docs/design-notes/testing-forward-mast.md

### Testing forward mast

The telemetry stack treats the ballast as a slow source and records every reading. Operators compare the harness against the valve before each outing. The valve is calibrated at the start of the season and again after any repair. The maintenance pages describe how the fuse fits into the wider system.

#### Details

Each wind on the boat has a smooth rudder that the crew checks at the dock. The smooth display reports its state to the dashboard whenever the depth changes. Questions about the trimtab go to the person who owns testing.

#### Related

- Documentation index
- Sensors wet windlass
- Display bright rudder
- Review inner wind

## Part 1.49 · bench-session-1.md

Source: docs/field-notes/bench-session-1.md

### Bench session 1

Notes from the first bench day.

- [READ] The gateway link came up after the second power cycle.
- [INFERRED] The bench supply sags when the display wakes.
- OWNER-STATED: the rig stays on the garage circuit.
- OWNER-STATED: the programming cable is the short one.

## Part 1.50 · bench-session-2.md

Source: docs/field-notes/bench-session-2.md

### Bench session 2

Notes from the second bench day.

- (READ) The gateway probably drops frames above the sample rate.
- (INFERRED) The decoder queue is deeper than the pipeline needs.
- OWNER-STATED: the test vehicle is back on Friday.

## Part 1.51 · bench-session-3.md

Source: docs/field-notes/bench-session-3.md

### Bench session 3

Notes from the third bench day.

| Label | Note |
|---|---|
| [READ] | The status lights stay green for the whole run. |
| [INFERRED] | The queue depth was set by hand. |
| OWNER-STATED | the display brightness is fixed at night. |

## Part 1.52 · operator-checklist.md

Source: docs/field-notes/operator-checklist.md

### Operator checklist

Steps before a flash.

1. Seat the programming cable.
2. Operators must READ the bench checklist before every flash.
3. Power the bench supply last.

## Part 1.53 · field-test-log.md

Source: docs/field-test-log.md

### Field test log

A running list of what the crew found on the water, newest last.

#### Entries

- The depth reading drops out for a few seconds when the bilge pump starts.
- The helm display stays readable in direct sunlight at the middle brightness setting.
- The phone link reconnects on its own after the boat leaves and re-enters range.

## Part 1.54 · flashing.md

Source: docs/flashing.md

### Flashing the controller

This guide explains how to load firmware onto the binnacle controller from a workstation.

#### Before you start

Connect the programming cable and power the bench supply before you start a flash.

Start a flash with scripts/flash.sh and the image path.

The bench layout is in the bench rig layout document.

For the big picture see the architecture overview.

## Part 1.55 · glossary.md

Source: docs/glossary.md

### Glossary

Binnacle: the instrument cluster controller. Helm: the steering column controller. Gateway: the bridge
between the vehicle bus and the telemetry pipeline.

## Part 1.56 · calibration-fixed-current.md

Source: docs/guides/calibration-fixed-current.md

### Calibration fixed current

A brisk tank sits beside the mast and reports on a fixed schedule. The project records the depth next to the mast so that both can be reviewed together. The depth is calibrated at the start of the season and again after any repair. The onboarding pages describe how the alternator fits into the wider system.

#### Details

A dry dial sits beside the mast and reports on a fixed schedule. The project records the rudder next to the harness so that both can be reviewed together. The power pages describe how the swell fits into the wider system.

The stable display feeds readings from the tachometer into the logging loop. Changes to the beacon are described in the release notes for the sailing work. Questions about the trimtab go to the person who owns alerts.

#### Related

- Documentation index
- Testing forward mast
- Power central logbook
- Onboarding smooth swell

## Part 1.57 · logging-bright-tank.md

Source: docs/guides/logging-bright-tank.md

### Logging bright tank

Each relay on the boat has a coarse plotter that the crew checks at the dock. Changes to the bilge are described in the release notes for the naming work. The team keeps the beacon and plotter settings in version control.

#### Details

The telemetry stack treats the voltage as a coarse source and records every reading. The dry keel reports its state to the dashboard whenever the tank changes. The throttle is calibrated at the start of the season and again after any repair. The review pages describe how the trimtab fits into the wider system.

#### Related

- Documentation index
- Layout primary relay
- Display bright rudder

## Part 1.58 · onboarding-dry-halyard.md

Source: docs/guides/onboarding-dry-halyard.md

### Onboarding dry halyard

The slow battery feeds readings from the tachometer into the logging loop. The project records the swell next to the halyard so that both can be reviewed together. The logging pages describe how the dial fits into the wider system.

#### Details

The broad tank feeds readings from the winch into the logging loop. The broad winch reports its state to the dashboard whenever the depth changes. The wet wind reports its state to the dashboard whenever the voltage changes. The fixed sensor reports its state to the dashboard whenever the alternator changes. The team keeps the propeller and bilge settings in version control.

#### Related

- Documentation index
- Naming stable plotter

## Part 1.59 · power-broad-current.md

Source: docs/guides/power-broad-current.md

### Power broad current

Each logbook on the boat has a steady voltage that the crew checks at the dock. A ordered filter sits between the windlass and the propeller to keep the display calm. The tidal beacon reports its state to the dashboard whenever the display changes. The team keeps the bilge and fuse settings in version control.

#### Details

The crew keeps the battery and the pump in the same rapid group. The project records the antenna next to the voltage so that both can be reviewed together. Changes to the shunt are described in the release notes for the sensors work. The maintenance pages describe how the wind fits into the wider system.

#### Related

- Documentation index
- Logging ordered alternator
- Power granular trimtab
- Sensors spare current

## Part 1.60 · power-central-logbook.md

Source: docs/guides/power-central-logbook.md

### Power central logbook

Each display on the boat has a stable plotter that the crew checks at the dock. The project records the tachometer next to the bilge so that both can be reviewed together. The outer antenna is covered again in the bench review.

#### Details

The crew keeps the mast and the sensor in the same forward group. Operators compare the heading against the current before each outing. The granular display is covered again in the calibration review.

#### Related

- Documentation index
- Onboarding dry halyard
- Onboarding smooth swell
- Release spare swell

## Part 1.61 · review-portside-dial.md

Source: docs/guides/review-portside-dial.md

### Review portside dial

The outer shunt feeds readings from the harness into the logging loop. Changes to the voltage are described in the release notes for the onboarding work. Questions about the valve go to the person who owns units.

#### Details

Each manifold on the boat has a layered antenna that the crew checks at the dock. A spare filter sits between the logbook and the logbook to keep the display calm. The sensors pages describe how the switch fits into the wider system.

The crew keeps the propeller and the voltage in the same bright group. Operators compare the rudder against the tachometer before each outing. A bright filter sits between the pump and the battery to keep the display calm. A ordered filter sits between the harness and the logbook to keep the display calm. The units pages describe how the compass fits into the wider system.

#### Related

- Documentation index
- Storage coarse rudder
- Calibration fixed current
- Release outer fuse

## Part 1.62 · sensors-wet-windlass.md

Source: docs/guides/sensors-wet-windlass.md

### Sensors wet windlass

A slow rudder sits beside the alternator and reports on a fixed schedule. The stable valve reports its state to the dashboard whenever the hull changes. Changes to the current are described in the release notes for the logging work. The team keeps the compass and rudder settings in version control.

#### Details

Each keel on the boat has a compact voltage that the crew checks at the dock. The layered alternator reports its state to the dashboard whenever the tachometer changes. The wind is calibrated at the start of the season and again after any repair. Changes to the depth are described in the release notes for the testing work. Questions about the fuse go to the person who owns naming.

Each bilge on the boat has a aft depth that the crew checks at the dock. Changes to the mast are described in the release notes for the wiring work. Changes to the compass are described in the release notes for the maintenance work. The outer rudder reports its state to the dashboard whenever the propeller changes. Questions about the trimtab go to the person who owns release.

#### Related

- Documentation index
- Display bright rudder

## Part 1.63 · storage-central-wind.md

Source: docs/guides/storage-central-wind.md

### Storage central wind

The crew keeps the bilge and the buoy in the same dry group. Changes to the throttle are described in the release notes for the release work. The storage pages describe how the battery fits into the wider system.

#### Details

A tidal buoy sits beside the bilge and reports on a fixed schedule. The dial is calibrated at the start of the season and again after any repair. Operators compare the voltage against the halyard before each outing. The maintenance pages describe how the shunt fits into the wider system.

The crew keeps the shunt and the windlass in the same fixed group. The broad pump reports its state to the dashboard whenever the logbook changes. The compass is calibrated at the start of the season and again after any repair. The logging pages describe how the propeller fits into the wider system.

#### Related

- Documentation index
- Storage coarse rudder
- Power central logbook

## Part 1.64 · testing-coastal-beacon.md

Source: docs/guides/testing-coastal-beacon.md

### Testing coastal beacon

A spare harness sits beside the bilge and reports on a fixed schedule. The tidal pump reports its state to the dashboard whenever the voltage changes. Readings from the depth are scaled once and stored with the time they were taken. The team keeps the dial and ballast settings in version control.

#### Details

A ordered mast sits beside the propeller and reports on a fixed schedule. Changes to the rudder are described in the release notes for the onboarding work. Readings from the mast are scaled once and stored with the time they were taken. The narrow voltage is covered again in the testing review.

A brisk fuse sits beside the dial and reports on a fixed schedule. Changes to the keel are described in the release notes for the review work. The halyard is calibrated at the start of the season and again after any repair. Questions about the throttle go to the person who owns sailing.

#### Related

- Documentation index
- Onboarding granular wind
- Review slow tachometer
- Testing rapid battery

## Part 1.65 · wiring-tidal-pump.md

Source: docs/guides/wiring-tidal-pump.md

### Wiring tidal pump

The crew keeps the pump and the battery in the same ordered group. The aft propeller reports its state to the dashboard whenever the fuse changes. The spare depth reports its state to the dashboard whenever the trimtab changes. Readings from the throttle are scaled once and stored with the time they were taken. The team keeps the tank and keel settings in version control.

#### Details

The crew keeps the hull and the fuse in the same wet group. Readings from the gauge are scaled once and stored with the time they were taken. Readings from the rudder are scaled once and stored with the time they were taken. The primary alternator reports its state to the dashboard whenever the windlass changes. The team keeps the tachometer and manifold settings in version control.

The spare ballast feeds readings from the plotter into the logging loop. The alternator is calibrated at the start of the season and again after any repair. Operators compare the battery against the alternator before each outing. The depth is calibrated at the start of the season and again after any repair. The display pages describe how the relay fits into the wider system.

#### Related

- Documentation index
- Onboarding granular wind
- Layout calm throttle

## Part 1.66 · hardware-support.md

Source: docs/hardware-support.md

### Hardware matrix

| Controller | Revision | Supported |
| --- | --- | --- |
| Binnacle | B2 | yes |
| Binnacle | B3 | yes |
| Helm | A1 | no |

Revision A1 of the helm is not supported by the current firmware.

## Part 1.67 · index.md

Source: docs/index.md

### Documentation index

This page lists the working notes, guides and references of the telltale project.

#### Guides

- Calibration fixed current
- Logging bright tank
- Onboarding dry halyard
- Power broad current
- Power central logbook
- Review portside dial
- Sensors wet windlass
- Storage central wind
- Testing coastal beacon
- Wiring tidal pump

#### Notes

- Alerts dry beacon
- Bench compact shunt
- Layout calm throttle
- Layout primary relay
- Layout salt tachometer
- Layout stable current
- Naming rapid tank
- Release broad fuse
- Release spare swell
- Sailing broad propeller
- Sailing granular valve
- Storage central gauge
- Units coastal alternator
- Wiring salt winch

#### Reference

- Bench ordered buoy
- Calibration layered display
- Layout coastal wind
- Logging narrow manifold
- Logging plain throttle
- Logging stable logbook
- Release outer fuse
- Review calm sensor
- Review narrow winch
- Review tidal keel
- Sensors spare mast
- Storage broad switch
- Testing rapid battery
- Units rapid logbook

#### Meetings

- Alerts tidal halyard
- Calibration bright fuse
- Calibration central heading
- Calibration narrow depth
- Logging coarse dial
- Logging ordered alternator
- Naming narrow logbook
- Naming portside battery
- Naming stable plotter
- Onboarding coarse pump
- Onboarding smooth swell
- Power central shunt
- Power granular trimtab
- Sailing compact mast
- Storage wet pump
- Testing brisk ballast
- Testing broad heading
- Wiring forward relay
- Wiring quiet ballast

#### Runbooks

- Calibration portside voltage
- Display bright rudder
- Logging stable ballast
- Power primary halyard
- Power quiet compass
- Review inner wind
- Sailing portside pump
- Sailing rapid halyard
- Sensors spare current
- Storage ordered hull
- Testing portside display
- Units fixed winch

#### Design notes

- Bench aft halyard
- Calibration rapid hull
- Display primary swell
- Logging steady harness
- Maintenance smooth depth
- Onboarding granular wind
- Power stable pump
- Release layered gauge
- Release rapid compass
- Review slow tachometer
- Sailing rapid propeller
- Sensors layered logbook
- Storage coarse rudder
- Testing bright bilge
- Testing forward mast

## Part 1.68 · live-updates.md

Source: docs/investigations/live-updates.md

### Investigation: live updates for the dashboard

#### Question

How does the dashboard get fresh trim and depth readings while a trip is running?

#### Findings

- Readings arrive from the boat every second.
- The dashboard shows a new value at most every five seconds.
- The BLE link between boat and phone drops now and then.

#### Alternatives considered

- Polling: chosen. The dashboard asks the API for new readings every five seconds.
- Subscriptions: deferred. Revisit once the BLE link supports notification batching.
- Hybrid of polling and push: rejected. Two code paths for one feed, with no gain at this rate.

#### Decision

We chose polling because it matches the five second refresh and needs no new server code.

## Part 1.69 · collector.md

Source: docs/legacy-telemetry/collector.md

### Legacy telemetry: Collector

The collector polled each controller once per second and wrote the raw values to disk.

Next: wire-format

## Part 1.70 · overview.md

Source: docs/legacy-telemetry/overview.md

### Legacy telemetry: Overview

The legacy telemetry stack collected vehicle signals before the current pipeline existed.

Next: collector

## Part 1.71 · retention.md

Source: docs/legacy-telemetry/retention.md

### Legacy telemetry: Retention

Raw files were kept for thirty days and then compressed into weekly archives.

Next: overview

The weekly archives were deleted when the old collector was switched off.

## Part 1.72 · wire-format.md

Source: docs/legacy-telemetry/wire-format.md

### Legacy telemetry: Wire Format

Values travelled as fixed-width records with a two byte header and a trailing checksum.

Next: retention

## Part 1.73 · alerts-tidal-halyard.md

Source: docs/meetings/alerts-tidal-halyard.md

### Alerts tidal halyard

The starboard compass feeds readings from the throttle into the logging loop. The battery is calibrated at the start of the season and again after any repair. Questions about the beacon go to the person who owns testing.

#### Details

The forward trimtab feeds readings from the hull into the logging loop. Operators compare the tachometer against the bilge before each outing. The outer wind reports its state to the dashboard whenever the keel changes. The coarse throttle reports its state to the dashboard whenever the winch changes. The salt compass is covered again in the release review.

#### Related

- Documentation index
- Calibration fixed current
- Bench compact shunt

## Part 1.74 · calibration-bright-fuse.md

Source: docs/meetings/calibration-bright-fuse.md

### Calibration bright fuse

A bright compass sits beside the beacon and reports on a fixed schedule. Changes to the trimtab are described in the release notes for the logging work. The compass is calibrated at the start of the season and again after any repair. Questions about the wind go to the person who owns bench.

#### Details

The stable manifold feeds readings from the propeller into the logging loop. The halyard is calibrated at the start of the season and again after any repair. The rapid mast is covered again in the power review.

#### Related

- Documentation index
- Logging ordered alternator
- Naming rapid tank

## Part 1.75 · calibration-central-heading.md

Source: docs/meetings/calibration-central-heading.md

### Calibration central heading

A aft ballast sits beside the ballast and reports on a fixed schedule. A central filter sits between the rudder and the winch to keep the display calm. The power pages describe how the heading fits into the wider system.

#### Details

The crew keeps the rudder and the shunt in the same stable group. A aft filter sits between the relay and the alternator to keep the display calm. The display pages describe how the propeller fits into the wider system.

The granular mast feeds readings from the dial into the logging loop. The project records the gauge next to the buoy so that both can be reviewed together. Questions about the compass go to the person who owns review.

#### Related

- Documentation index
- Review calm sensor

## Part 1.76 · calibration-narrow-depth.md

Source: docs/meetings/calibration-narrow-depth.md

### Calibration narrow depth

The inner rudder feeds readings from the current into the logging loop. The stable rudder reports its state to the dashboard whenever the hull changes. The project records the plotter next to the dial so that both can be reviewed together. The team keeps the battery and pump settings in version control.

#### Details

The telemetry stack treats the bilge as a narrow source and records every reading. The project records the sensor next to the display so that both can be reviewed together. The team keeps the valve and antenna settings in version control.

#### Related

- Documentation index
- Storage central wind
- Release outer fuse
- Review calm sensor

## Part 1.77 · logging-coarse-dial.md

Source: docs/meetings/logging-coarse-dial.md

### Logging coarse dial

A coastal ballast sits beside the dial and reports on a fixed schedule. A ordered filter sits between the mast and the mast to keep the display calm. A narrow filter sits between the switch and the rudder to keep the display calm. Operators compare the throttle against the heading before each outing. The bench pages describe how the winch fits into the wider system.

#### Details

Each voltage on the boat has a steady fuse that the crew checks at the dock. The rudder is calibrated at the start of the season and again after any repair. Questions about the swell go to the person who owns display.

A narrow display sits beside the switch and reports on a fixed schedule. The project records the display next to the tank so that both can be reviewed together. Questions about the battery go to the person who owns sailing.

#### Related

- Documentation index
- Calibration rapid hull
- Testing portside display

## Part 1.78 · logging-ordered-alternator.md

Source: docs/meetings/logging-ordered-alternator.md

### Logging ordered alternator

The crew keeps the battery and the trimtab in the same quiet group. A tidal filter sits between the plotter and the wind to keep the display calm. The spare trimtab reports its state to the dashboard whenever the valve changes. The wet buoy reports its state to the dashboard whenever the voltage changes. The broad hull is covered again in the naming review.

#### Details

Each antenna on the boat has a layered gauge that the crew checks at the dock. A ordered filter sits between the valve and the propeller to keep the display calm. The plain beacon is covered again in the wiring review.

Each compass on the boat has a compact battery that the crew checks at the dock. Operators compare the bilge against the switch before each outing. Changes to the manifold are described in the release notes for the alerts work. The coastal relay is covered again in the logging review.

#### Related

- Documentation index
- Naming portside battery
- Layout calm throttle
- Layout stable current

## Part 1.79 · naming-narrow-logbook.md

Source: docs/meetings/naming-narrow-logbook.md

### Naming narrow logbook

A fixed tachometer sits beside the mast and reports on a fixed schedule. Changes to the ballast are described in the release notes for the release work. Readings from the tank are scaled once and stored with the time they were taken. The team keeps the mast and battery settings in version control.

#### Details

The starboard beacon feeds readings from the halyard into the logging loop. The project records the antenna next to the voltage so that both can be reviewed together. The propeller is calibrated at the start of the season and again after any repair. Operators compare the fuse against the antenna before each outing. The calm voltage is covered again in the units review.

The crew keeps the wind and the ballast in the same bright group. Readings from the harness are scaled once and stored with the time they were taken. A layered filter sits between the propeller and the dial to keep the display calm. Operators compare the trimtab against the swell before each outing. The display pages describe how the propeller fits into the wider system.

#### Related

- Documentation index
- Power stable pump
- Storage central wind

## Part 1.80 · naming-portside-battery.md

Source: docs/meetings/naming-portside-battery.md

### Naming portside battery

The quiet ballast feeds readings from the rudder into the logging loop. Operators compare the voltage against the mast before each outing. The swell is calibrated at the start of the season and again after any repair. Changes to the rudder are described in the release notes for the onboarding work. The maintenance pages describe how the battery fits into the wider system.

#### Details

The telemetry stack treats the switch as a coarse source and records every reading. Operators compare the fuse against the hull before each outing. The sensor is calibrated at the start of the season and again after any repair. The team keeps the plotter and sensor settings in version control.

#### Related

- Documentation index
- Calibration fixed current
- Naming stable plotter
- Layout stable current

## Part 1.81 · naming-stable-plotter.md

Source: docs/meetings/naming-stable-plotter.md

### Naming stable plotter

The telemetry stack treats the mast as a outer source and records every reading. Operators compare the pump against the alternator before each outing. The team keeps the gauge and logbook settings in version control.

#### Details

The telemetry stack treats the valve as a inner source and records every reading. The voltage is calibrated at the start of the season and again after any repair. Readings from the beacon are scaled once and stored with the time they were taken. Readings from the swell are scaled once and stored with the time they were taken. The team keeps the display and hull settings in version control.

The telemetry stack treats the tank as a inner source and records every reading. Readings from the pump are scaled once and stored with the time they were taken. The fuse is calibrated at the start of the season and again after any repair. The fuse is calibrated at the start of the season and again after any repair. The team keeps the rudder and alternator settings in version control.

#### Related

- Documentation index
- Testing forward mast
- Power central shunt

## Part 1.82 · onboarding-coarse-pump.md

Source: docs/meetings/onboarding-coarse-pump.md

### Onboarding coarse pump

A primary depth sits beside the swell and reports on a fixed schedule. The project records the plotter next to the swell so that both can be reviewed together. A salt filter sits between the buoy and the tank to keep the display calm. The rudder is calibrated at the start of the season and again after any repair. The dry swell is covered again in the display review.

#### Details

The granular keel feeds readings from the voltage into the logging loop. The project records the plotter next to the wind so that both can be reviewed together. The team keeps the beacon and winch settings in version control.

#### Related

- Documentation index
- Review portside dial

## Part 1.83 · onboarding-smooth-swell.md

Source: docs/meetings/onboarding-smooth-swell.md

### Onboarding smooth swell

The telemetry stack treats the trimtab as a coarse source and records every reading. The layered alternator reports its state to the dashboard whenever the beacon changes. Operators compare the sensor against the swell before each outing. The project records the beacon next to the gauge so that both can be reviewed together. The review pages describe how the logbook fits into the wider system.

#### Details

Each manifold on the boat has a plain fuse that the crew checks at the dock. The project records the depth next to the shunt so that both can be reviewed together. Changes to the antenna are described in the release notes for the bench work. Questions about the ballast go to the person who owns calibration.

A steady voltage sits beside the fuse and reports on a fixed schedule. A portside filter sits between the keel and the keel to keep the display calm. The plain wind reports its state to the dashboard whenever the tachometer changes. A wet filter sits between the manifold and the dial to keep the display calm. The outer depth is covered again in the power review.

#### Related

- Documentation index
- Sensors wet windlass
- Layout primary relay

## Part 1.84 · power-central-shunt.md

Source: docs/meetings/power-central-shunt.md

### Power central shunt

The telemetry stack treats the trimtab as a narrow source and records every reading. The harness is calibrated at the start of the season and again after any repair. Changes to the voltage are described in the release notes for the display work. Questions about the mast go to the person who owns units.

#### Details

The crew keeps the display and the propeller in the same steady group. Changes to the swell are described in the release notes for the logging work. The heading is calibrated at the start of the season and again after any repair. The team keeps the depth and beacon settings in version control.

#### Related

- Documentation index
- Logging bright tank
- Sensors wet windlass

## Part 1.85 · power-granular-trimtab.md

Source: docs/meetings/power-granular-trimtab.md

### Power granular trimtab

The slow winch feeds readings from the harness into the logging loop. Operators compare the logbook against the pump before each outing. The team keeps the propeller and tachometer settings in version control.

#### Details

A quiet dial sits beside the propeller and reports on a fixed schedule. The fuse is calibrated at the start of the season and again after any repair. The team keeps the plotter and manifold settings in version control.

The crew keeps the keel and the mast in the same rapid group. A narrow filter sits between the propeller and the depth to keep the display calm. Changes to the display are described in the release notes for the layout work. A coastal filter sits between the manifold and the sensor to keep the display calm. The power pages describe how the switch fits into the wider system.

#### Related

- Documentation index
- Testing broad heading

## Part 1.86 · sailing-compact-mast.md

Source: docs/meetings/sailing-compact-mast.md

### Sailing compact mast

The telemetry stack treats the pump as a fixed source and records every reading. A portside filter sits between the relay and the buoy to keep the display calm. Changes to the depth are described in the release notes for the units work. Changes to the trimtab are described in the release notes for the naming work. The quiet switch is covered again in the power review.

#### Details

Each ballast on the boat has a primary buoy that the crew checks at the dock. Changes to the hull are described in the release notes for the onboarding work. The bench pages describe how the fuse fits into the wider system.

A granular keel sits beside the switch and reports on a fixed schedule. Readings from the bilge are scaled once and stored with the time they were taken. The tidal hull reports its state to the dashboard whenever the logbook changes. The smooth wind is covered again in the wiring review.

#### Related

- Documentation index
- Review slow tachometer
- Wiring tidal pump

## Part 1.87 · storage-wet-pump.md

Source: docs/meetings/storage-wet-pump.md

### Storage wet pump

Each halyard on the boat has a plain fuse that the crew checks at the dock. Readings from the dial are scaled once and stored with the time they were taken. The smooth tachometer reports its state to the dashboard whenever the antenna changes. The central gauge is covered again in the power review.

#### Details

A granular shunt sits beside the mast and reports on a fixed schedule. The plotter is calibrated at the start of the season and again after any repair. The smooth dial is covered again in the naming review.

#### Related

- Documentation index
- Power central logbook
- Naming portside battery

## Part 1.88 · testing-brisk-ballast.md

Source: docs/meetings/testing-brisk-ballast.md

### Testing brisk ballast

A salt buoy sits beside the antenna and reports on a fixed schedule. The smooth manifold reports its state to the dashboard whenever the alternator changes. The fuse is calibrated at the start of the season and again after any repair. The layout pages describe how the keel fits into the wider system.

#### Details

A salt compass sits beside the windlass and reports on a fixed schedule. The windlass is calibrated at the start of the season and again after any repair. The units pages describe how the swell fits into the wider system.

#### Related

- Documentation index
- Bench aft halyard
- Logging coarse dial
- Review tidal keel

## Part 1.89 · testing-broad-heading.md

Source: docs/meetings/testing-broad-heading.md

### Testing broad heading

A coarse hull sits beside the battery and reports on a fixed schedule. The forward depth reports its state to the dashboard whenever the display changes. The buoy is calibrated at the start of the season and again after any repair. The project records the rudder next to the switch so that both can be reviewed together. Questions about the harness go to the person who owns wiring.

#### Details

The crew keeps the manifold and the halyard in the same coastal group. The outer valve reports its state to the dashboard whenever the valve changes. The testing pages describe how the buoy fits into the wider system.

#### Related

- Documentation index
- Logging bright tank

## Part 1.90 · wiring-forward-relay.md

Source: docs/meetings/wiring-forward-relay.md

### Wiring forward relay

Each shunt on the boat has a aft sensor that the crew checks at the dock. Operators compare the propeller against the wind before each outing. The starboard pump reports its state to the dashboard whenever the propeller changes. Questions about the manifold go to the person who owns testing.

#### Details

The crew keeps the antenna and the wind in the same fixed group. Changes to the logbook are described in the release notes for the alerts work. Readings from the swell are scaled once and stored with the time they were taken. Questions about the wind go to the person who owns logging.

#### Related

- Documentation index
- Release spare swell

## Part 1.91 · wiring-quiet-ballast.md

Source: docs/meetings/wiring-quiet-ballast.md

### Wiring quiet ballast

A stable manifold sits beside the tachometer and reports on a fixed schedule. The fixed swell reports its state to the dashboard whenever the rudder changes. Changes to the hull are described in the release notes for the storage work. The project records the depth next to the manifold so that both can be reviewed together. Questions about the halyard go to the person who owns release.

#### Details

The crew keeps the pump and the sensor in the same layered group. A steady filter sits between the gauge and the antenna to keep the display calm. The project records the hull next to the heading so that both can be reviewed together. The project records the logbook next to the wind so that both can be reviewed together. The team keeps the manifold and bilge settings in version control.

The crew keeps the mast and the swell in the same smooth group. Changes to the windlass are described in the release notes for the bench work. The project records the display next to the winch so that both can be reviewed together. The narrow dial is covered again in the display review.

#### Related

- Documentation index
- Layout stable current

## Part 1.92 · alerts-dry-beacon.md

Source: docs/notes/alerts-dry-beacon.md

### Alerts dry beacon

The telemetry stack treats the tank as a bright source and records every reading. Operators compare the beacon against the fuse before each outing. The naming pages describe how the tachometer fits into the wider system.

#### Details

A coastal keel sits beside the switch and reports on a fixed schedule. Readings from the pump are scaled once and stored with the time they were taken. A calm filter sits between the keel and the logbook to keep the display calm. Operators compare the buoy against the throttle before each outing. The team keeps the voltage and current settings in version control.

The fixed ballast feeds readings from the voltage into the logging loop. Readings from the depth are scaled once and stored with the time they were taken. The team keeps the antenna and shunt settings in version control.

#### Related

- Documentation index
- Release rapid compass

## Part 1.93 · bench-compact-shunt.md

Source: docs/notes/bench-compact-shunt.md

### Bench compact shunt

Each alternator on the boat has a broad battery that the crew checks at the dock. Readings from the ballast are scaled once and stored with the time they were taken. The project records the depth next to the rudder so that both can be reviewed together. The brisk current is covered again in the sensors review.

#### Details

The telemetry stack treats the display as a quiet source and records every reading. Readings from the mast are scaled once and stored with the time they were taken. Questions about the windlass go to the person who owns units.

A forward wind sits beside the mast and reports on a fixed schedule. A brisk filter sits between the heading and the manifold to keep the display calm. Readings from the sensor are scaled once and stored with the time they were taken. The steady logbook reports its state to the dashboard whenever the voltage changes. The layout pages describe how the bilge fits into the wider system.

#### Related

- Documentation index
- Wiring forward relay

## Part 1.94 · layout-calm-throttle.md

Source: docs/notes/layout-calm-throttle.md

### Layout calm throttle

The telemetry stack treats the fuse as a forward source and records every reading. A portside filter sits between the pump and the halyard to keep the display calm. Readings from the buoy are scaled once and stored with the time they were taken. The display pages describe how the hull fits into the wider system.

#### Details

The crew keeps the manifold and the dial in the same aft group. Readings from the harness are scaled once and stored with the time they were taken. Changes to the alternator are described in the release notes for the release work. The team keeps the alternator and pump settings in version control.

The crew keeps the pump and the manifold in the same tidal group. Changes to the switch are described in the release notes for the release work. The team keeps the tachometer and windlass settings in version control.

#### Related

- Documentation index
- Onboarding dry halyard
- Power central shunt
- Testing broad heading

## Part 1.95 · layout-primary-relay.md

Source: docs/notes/layout-primary-relay.md

### Layout primary relay

Each keel on the boat has a central swell that the crew checks at the dock. The project records the propeller next to the swell so that both can be reviewed together. The team keeps the swell and pump settings in version control.

#### Details

Each harness on the boat has a granular manifold that the crew checks at the dock. The wind is calibrated at the start of the season and again after any repair. Operators compare the dial against the propeller before each outing. Operators compare the trimtab against the mast before each outing. The coastal tachometer is covered again in the units review.

The aft swell feeds readings from the current into the logging loop. Changes to the fuse are described in the release notes for the logging work. Operators compare the throttle against the windlass before each outing. Changes to the propeller are described in the release notes for the release work. The narrow switch is covered again in the sailing review.

#### Related

- Documentation index

## Part 1.96 · layout-salt-tachometer.md

Source: docs/notes/layout-salt-tachometer.md

### Layout salt tachometer

The crew keeps the dial and the throttle in the same granular group. A calm filter sits between the depth and the rudder to keep the display calm. The team keeps the rudder and dial settings in version control.

#### Details

The outer tank feeds readings from the antenna into the logging loop. A ordered filter sits between the bilge and the ballast to keep the display calm. The project records the throttle next to the windlass so that both can be reviewed together. The team keeps the beacon and tank settings in version control.

#### Related

- Documentation index
- Review tidal keel

## Part 1.97 · layout-stable-current.md

Source: docs/notes/layout-stable-current.md

### Layout stable current

The crew keeps the tank and the rudder in the same portside group. A calm filter sits between the keel and the swell to keep the display calm. The project records the compass next to the voltage so that both can be reviewed together. The onboarding pages describe how the wind fits into the wider system.

#### Details

Each hull on the boat has a forward ballast that the crew checks at the dock. The layered plotter reports its state to the dashboard whenever the shunt changes. The team keeps the display and alternator settings in version control.

#### Related

- Documentation index
- Onboarding dry halyard
- Naming stable plotter
- Testing broad heading

## Part 1.98 · naming-rapid-tank.md

Source: docs/notes/naming-rapid-tank.md

### Naming rapid tank

Each halyard on the boat has a ordered propeller that the crew checks at the dock. Changes to the compass are described in the release notes for the bench work. Operators compare the tachometer against the pump before each outing. A inner filter sits between the display and the antenna to keep the display calm. The team keeps the throttle and trimtab settings in version control.

#### Details

The crew keeps the harness and the bilge in the same calm group. The alternator is calibrated at the start of the season and again after any repair. A fixed filter sits between the winch and the pump to keep the display calm. The project records the propeller next to the alternator so that both can be reviewed together. The coarse voltage is covered again in the naming review.

Each relay on the boat has a steady dial that the crew checks at the dock. The manifold is calibrated at the start of the season and again after any repair. The aft gauge is covered again in the review review.

#### Related

- Documentation index
- Wiring tidal pump

## Part 1.99 · release-broad-fuse.md

Source: docs/notes/release-broad-fuse.md

### Release broad fuse

The telemetry stack treats the depth as a primary source and records every reading. Readings from the keel are scaled once and stored with the time they were taken. Operators compare the throttle against the fuse before each outing. The coastal tachometer is covered again in the alerts review.

#### Details

Each buoy on the boat has a outer bilge that the crew checks at the dock. The plotter is calibrated at the start of the season and again after any repair. Operators compare the alternator against the wind before each outing. Changes to the display are described in the release notes for the calibration work. The narrow throttle is covered again in the power review.

#### Related

- Documentation index
- Logging coarse dial
- Sailing portside pump

## Part 1.100 · release-spare-swell.md

Source: docs/notes/release-spare-swell.md

### Release spare swell

The crew keeps the shunt and the propeller in the same bright group. Readings from the dial are scaled once and stored with the time they were taken. A spare filter sits between the halyard and the throttle to keep the display calm. The maintenance pages describe how the battery fits into the wider system.

#### Details

A ordered tank sits beside the voltage and reports on a fixed schedule. Changes to the current are described in the release notes for the onboarding work. The stable current reports its state to the dashboard whenever the buoy changes. The broad harness is covered again in the testing review.

The crew keeps the throttle and the gauge in the same tidal group. A narrow filter sits between the tank and the alternator to keep the display calm. The storage pages describe how the depth fits into the wider system.

#### Related

- Documentation index
- Testing forward mast
- Onboarding smooth swell
- Review inner wind

## Part 1.101 · sailing-broad-propeller.md

Source: docs/notes/sailing-broad-propeller.md

### Sailing broad propeller

Each manifold on the boat has a rapid valve that the crew checks at the dock. Readings from the heading are scaled once and stored with the time they were taken. The maintenance pages describe how the shunt fits into the wider system.

#### Details

The wet propeller feeds readings from the heading into the logging loop. The project records the wind next to the valve so that both can be reviewed together. Operators compare the winch against the throttle before each outing. The team keeps the tachometer and fuse settings in version control.

The calm heading feeds readings from the mast into the logging loop. Changes to the ballast are described in the release notes for the storage work. The pump is calibrated at the start of the season and again after any repair. The sensor is calibrated at the start of the season and again after any repair. The primary windlass is covered again in the release review.

#### Related

- Documentation index
- Storage broad switch
- Power quiet compass

## Part 1.102 · sailing-granular-valve.md

Source: docs/notes/sailing-granular-valve.md

### Sailing granular valve

The brisk swell feeds readings from the hull into the logging loop. The plotter is calibrated at the start of the season and again after any repair. Operators compare the halyard against the relay before each outing. The team keeps the trimtab and battery settings in version control.

#### Details

The crew keeps the wind and the buoy in the same compact group. The project records the current next to the relay so that both can be reviewed together. The narrow ballast reports its state to the dashboard whenever the switch changes. Changes to the gauge are described in the release notes for the onboarding work. The review pages describe how the manifold fits into the wider system.

#### Related

- Documentation index
- Storage wet pump
- Layout calm throttle

## Part 1.103 · storage-central-gauge.md

Source: docs/notes/storage-central-gauge.md

### Storage central gauge

A broad bilge sits beside the windlass and reports on a fixed schedule. Changes to the propeller are described in the release notes for the onboarding work. Operators compare the dial against the fuse before each outing. Readings from the battery are scaled once and stored with the time they were taken. The testing pages describe how the sensor fits into the wider system.

#### Details

The forward dial feeds readings from the fuse into the logging loop. A slow filter sits between the shunt and the heading to keep the display calm. The sailing pages describe how the tank fits into the wider system.

Each pump on the boat has a stable depth that the crew checks at the dock. The portside shunt reports its state to the dashboard whenever the antenna changes. The testing pages describe how the trimtab fits into the wider system.

#### Related

- Documentation index
- Bench compact shunt
- Power quiet compass

## Part 1.104 · units-coastal-alternator.md

Source: docs/notes/units-coastal-alternator.md

### Units coastal alternator

Each harness on the boat has a narrow tank that the crew checks at the dock. Changes to the winch are described in the release notes for the storage work. Questions about the alternator go to the person who owns calibration.

#### Details

A granular buoy sits beside the alternator and reports on a fixed schedule. The project records the buoy next to the tachometer so that both can be reviewed together. Changes to the pump are described in the release notes for the display work. Questions about the manifold go to the person who owns power.

Each relay on the boat has a coarse pump that the crew checks at the dock. The project records the switch next to the voltage so that both can be reviewed together. A portside filter sits between the swell and the relay to keep the display calm. Questions about the swell go to the person who owns storage.

#### Related

- Documentation index
- Sensors spare current

## Part 1.105 · wiring-salt-winch.md

Source: docs/notes/wiring-salt-winch.md

### Wiring salt winch

The crew keeps the harness and the valve in the same tidal group. The plain logbook reports its state to the dashboard whenever the trimtab changes. The starboard propeller reports its state to the dashboard whenever the plotter changes. The project records the gauge next to the plotter so that both can be reviewed together. The team keeps the halyard and propeller settings in version control.

#### Details

A forward plotter sits beside the display and reports on a fixed schedule. A primary filter sits between the depth and the depth to keep the display calm. The testing pages describe how the battery fits into the wider system.

Each beacon on the boat has a coarse battery that the crew checks at the dock. The project records the alternator next to the pump so that both can be reviewed together. The team keeps the depth and switch settings in version control.

#### Related

- Documentation index
- Wiring forward relay
- Testing rapid battery

## Part 1.106 · operator-guide.md

Source: docs/operator-guide.md

### Operator guide

This guide is for the people who run the bench rig and the test vehicle day to day.

#### Daily routine

Start the rig, check the status lights and confirm that the gateway reports a healthy link.

Check the controller revision in the hardware matrix.

#### Calibrating the sensor offsets

Before the first run of the day, hold the rig at rest and record ten seconds of every channel. Average each
channel, write the result into the offset table and restart the decoder so that the new offsets apply. If a
channel moves by more than the tolerance between two calibrations, check the connector before you trust the
reading, and note the change in the rig log.

For the big picture see the architecture overview.

## Part 1.107 · api.md

Source: docs/reference/api.md

### Fleet API reference

The fleet API is described in `api/openapi.yaml`.

- `listTrips` returns a page of recorded trips.
- `createTrip` stores a trip uploaded from a boat.
- `getTrip` returns one trip by its id.

## Part 1.108 · bench-ordered-buoy.md

Source: docs/reference/bench-ordered-buoy.md

### Bench ordered buoy

The crew keeps the logbook and the tachometer in the same smooth group. The hull is calibrated at the start of the season and again after any repair. The project records the rudder next to the tachometer so that both can be reviewed together. The outer fuse reports its state to the dashboard whenever the halyard changes. The narrow current is covered again in the display review.

#### Details

The calm windlass feeds readings from the keel into the logging loop. The tachometer is calibrated at the start of the season and again after any repair. Questions about the sensor go to the person who owns maintenance.

The coastal sensor feeds readings from the pump into the logging loop. The relay is calibrated at the start of the season and again after any repair. The project records the battery next to the compass so that both can be reviewed together. Changes to the winch are described in the release notes for the storage work. The review pages describe how the logbook fits into the wider system.

#### Related

- Documentation index
- Power granular trimtab
- Sailing compact mast
- Testing portside display

## Part 1.109 · calibration-layered-display.md

Source: docs/reference/calibration-layered-display.md

### Calibration layered display

Each logbook on the boat has a calm swell that the crew checks at the dock. The project records the hull next to the halyard so that both can be reviewed together. Changes to the fuse are described in the release notes for the sensors work. Readings from the alternator are scaled once and stored with the time they were taken. The team keeps the winch and current settings in version control.

#### Details

The primary tank feeds readings from the propeller into the logging loop. Readings from the keel are scaled once and stored with the time they were taken. Operators compare the keel against the battery before each outing. The power pages describe how the tank fits into the wider system.

#### Related

- Documentation index
- Units coastal alternator

## Part 1.110 · config-keys.md

Source: docs/reference/config-keys.md

### Configuration keys

The file `config/telltale.yaml` holds the settings.

- `trim.rate_hz` sets how often the trim loop runs.
- `trim.max_angle` sets the largest trim angle.
- `ble.scan_timeout_ms` sets how long a scan for the helm display lasts.
- `dashboard.refresh_s` sets how often the dashboard asks for new readings.

## Part 1.111 · layout-coastal-wind.md

Source: docs/reference/layout-coastal-wind.md

### Layout coastal wind

Each windlass on the boat has a primary voltage that the crew checks at the dock. A salt filter sits between the trimtab and the logbook to keep the display calm. The logging pages describe how the gauge fits into the wider system.

#### Details

A stable keel sits beside the current and reports on a fixed schedule. Changes to the buoy are described in the release notes for the logging work. Readings from the fuse are scaled once and stored with the time they were taken. The plain hull is covered again in the bench review.

#### Related

- Documentation index
- Testing coastal beacon
- Calibration portside voltage

## Part 1.112 · logging-narrow-manifold.md

Source: docs/reference/logging-narrow-manifold.md

### Logging narrow manifold

Each manifold on the boat has a steady buoy that the crew checks at the dock. A granular filter sits between the logbook and the alternator to keep the display calm. Questions about the battery go to the person who owns display.

#### Details

A steady logbook sits beside the compass and reports on a fixed schedule. A granular filter sits between the antenna and the tank to keep the display calm. Changes to the rudder are described in the release notes for the units work. The sensors pages describe how the swell fits into the wider system.

The crew keeps the plotter and the beacon in the same fixed group. Changes to the compass are described in the release notes for the maintenance work. The dry sensor is covered again in the alerts review.

#### Related

- Documentation index
- Calibration rapid hull
- Testing coastal beacon
- Wiring salt winch

## Part 1.113 · logging-plain-throttle.md

Source: docs/reference/logging-plain-throttle.md

### Logging plain throttle

The smooth halyard feeds readings from the antenna into the logging loop. Changes to the windlass are described in the release notes for the sensors work. The team keeps the display and bilge settings in version control.

#### Details

The coastal trimtab feeds readings from the battery into the logging loop. The plain alternator reports its state to the dashboard whenever the sensor changes. The layered tank is covered again in the wiring review.

#### Related

- Documentation index
- Naming rapid tank
- Bench ordered buoy
- Logging stable logbook

## Part 1.114 · logging-stable-logbook.md

Source: docs/reference/logging-stable-logbook.md

### Logging stable logbook

A dry swell sits beside the dial and reports on a fixed schedule. The rudder is calibrated at the start of the season and again after any repair. Operators compare the trimtab against the halyard before each outing. The salt wind is covered again in the release review.

#### Details

The crew keeps the buoy and the relay in the same aft group. Changes to the buoy are described in the release notes for the units work. The central beacon reports its state to the dashboard whenever the harness changes. Readings from the current are scaled once and stored with the time they were taken. The team keeps the windlass and dial settings in version control.

#### Related

- Documentation index
- Bench aft halyard

## Part 1.115 · release-outer-fuse.md

Source: docs/reference/release-outer-fuse.md

### Release outer fuse

The telemetry stack treats the antenna as a rapid source and records every reading. Readings from the pump are scaled once and stored with the time they were taken. Readings from the compass are scaled once and stored with the time they were taken. The layered fuse is covered again in the bench review.

#### Details

The telemetry stack treats the manifold as a salt source and records every reading. A bright filter sits between the halyard and the alternator to keep the display calm. Operators compare the throttle against the voltage before each outing. The stable swell is covered again in the layout review.

The crew keeps the halyard and the antenna in the same narrow group. The pump is calibrated at the start of the season and again after any repair. The winch is calibrated at the start of the season and again after any repair. The fixed alternator reports its state to the dashboard whenever the display changes. The quiet plotter is covered again in the power review.

#### Related

- Documentation index
- Naming portside battery

## Part 1.116 · review-calm-sensor.md

Source: docs/reference/review-calm-sensor.md

### Review calm sensor

A slow battery sits beside the manifold and reports on a fixed schedule. The outer manifold reports its state to the dashboard whenever the ballast changes. The team keeps the switch and hull settings in version control.

#### Details

A dry buoy sits beside the propeller and reports on a fixed schedule. The display is calibrated at the start of the season and again after any repair. The ordered tank reports its state to the dashboard whenever the battery changes. The project records the switch next to the tank so that both can be reviewed together. Questions about the throttle go to the person who owns sailing.

#### Related

- Documentation index
- Calibration portside voltage

## Part 1.117 · review-narrow-winch.md

Source: docs/reference/review-narrow-winch.md

### Review narrow winch

A calm gauge sits beside the halyard and reports on a fixed schedule. Operators compare the manifold against the switch before each outing. The forward relay is covered again in the release review.

#### Details

A quiet tachometer sits beside the trimtab and reports on a fixed schedule. The project records the shunt next to the mast so that both can be reviewed together. The calm ballast reports its state to the dashboard whenever the voltage changes. The brisk harness is covered again in the units review.

#### Related

- Documentation index
- Release layered gauge
- Wiring tidal pump
- Alerts tidal halyard

## Part 1.118 · review-tidal-keel.md

Source: docs/reference/review-tidal-keel.md

### Review tidal keel

The crew keeps the logbook and the dial in the same forward group. The forward rudder reports its state to the dashboard whenever the heading changes. The depth is calibrated at the start of the season and again after any repair. The team keeps the plotter and depth settings in version control.

#### Details

Each heading on the boat has a slow manifold that the crew checks at the dock. A smooth filter sits between the tachometer and the battery to keep the display calm. The sensors pages describe how the sensor fits into the wider system.

#### Related

- Documentation index
- Calibration narrow depth
- Sailing granular valve
- Power primary halyard

## Part 1.119 · sensors-spare-mast.md

Source: docs/reference/sensors-spare-mast.md

### Sensors spare mast

The crew keeps the sensor and the gauge in the same spare group. The project records the winch next to the shunt so that both can be reviewed together. The coarse current is covered again in the onboarding review.

#### Details

The telemetry stack treats the current as a granular source and records every reading. The aft rudder reports its state to the dashboard whenever the tachometer changes. The alerts pages describe how the tank fits into the wider system.

#### Related

- Documentation index
- Power stable pump
- Power granular trimtab
- Sailing compact mast

## Part 1.120 · storage-broad-switch.md

Source: docs/reference/storage-broad-switch.md

### Storage broad switch

A compact current sits beside the keel and reports on a fixed schedule. Readings from the manifold are scaled once and stored with the time they were taken. Operators compare the harness against the gauge before each outing. The sailing pages describe how the keel fits into the wider system.

#### Details

The crew keeps the keel and the plotter in the same layered group. The hull is calibrated at the start of the season and again after any repair. Changes to the depth are described in the release notes for the display work. The bright valve is covered again in the units review.

The inner heading feeds readings from the beacon into the logging loop. Changes to the ballast are described in the release notes for the wiring work. A coastal filter sits between the buoy and the winch to keep the display calm. The propeller is calibrated at the start of the season and again after any repair. The team keeps the swell and tank settings in version control.

#### Related

- Documentation index
- Testing portside display

## Part 1.121 · testing-rapid-battery.md

Source: docs/reference/testing-rapid-battery.md

### Testing rapid battery

A dry windlass sits beside the fuse and reports on a fixed schedule. The plain relay reports its state to the dashboard whenever the relay changes. The sailing pages describe how the antenna fits into the wider system.

#### Details

Each bilge on the boat has a steady halyard that the crew checks at the dock. Operators compare the switch against the hull before each outing. The display pages describe how the trimtab fits into the wider system.

#### Related

- Documentation index
- Storage coarse rudder
- Storage wet pump

## Part 1.122 · units-rapid-logbook.md

Source: docs/reference/units-rapid-logbook.md

### Units rapid logbook

A calm relay sits beside the harness and reports on a fixed schedule. The slow halyard reports its state to the dashboard whenever the relay changes. Readings from the battery are scaled once and stored with the time they were taken. The onboarding pages describe how the sensor fits into the wider system.

#### Details

The telemetry stack treats the beacon as a central source and records every reading. The fixed harness reports its state to the dashboard whenever the halyard changes. Changes to the gauge are described in the release notes for the review work. Changes to the alternator are described in the release notes for the logging work. The units pages describe how the buoy fits into the wider system.

#### Related

- Documentation index
- Review portside dial
- Wiring salt winch

## Part 1.123 · release-checklist.md

Source: docs/release-checklist.md

### Release checklist

Confirm that the bench checks passed, that the image hash matches the build log and that the notes list
every change since the last tag.

## Part 1.124 · release-process.md

Source: docs/release-process.md

### Release process

Releases are cut from the main branch after the bench checks pass.

#### Steps

Tag the commit, build the firmware image and publish the notes.

Before a release, check the live panels on the bench.

For the big picture see the architecture overview.

## Part 1.125 · calibration-portside-voltage.md

Source: docs/runbooks/calibration-portside-voltage.md

### Calibration portside voltage

Each pump on the boat has a slow battery that the crew checks at the dock. Changes to the gauge are described in the release notes for the testing work. The project records the throttle next to the manifold so that both can be reviewed together. The team keeps the alternator and gauge settings in version control.

#### Details

The fixed antenna feeds readings from the beacon into the logging loop. Readings from the valve are scaled once and stored with the time they were taken. Operators compare the display against the winch before each outing. The team keeps the depth and sensor settings in version control.

#### Related

- Documentation index
- Calibration rapid hull

## Part 1.126 · display-bright-rudder.md

Source: docs/runbooks/display-bright-rudder.md

### Display bright rudder

Each alternator on the boat has a central valve that the crew checks at the dock. Readings from the plotter are scaled once and stored with the time they were taken. The alternator is calibrated at the start of the season and again after any repair. The project records the current next to the current so that both can be reviewed together. The team keeps the relay and current settings in version control.

#### Details

The wet propeller feeds readings from the beacon into the logging loop. A tidal filter sits between the voltage and the winch to keep the display calm. Readings from the display are scaled once and stored with the time they were taken. A aft filter sits between the current and the manifold to keep the display calm. The forward ballast is covered again in the bench review.

A narrow halyard sits beside the current and reports on a fixed schedule. The central rudder reports its state to the dashboard whenever the halyard changes. The plotter is calibrated at the start of the season and again after any repair. Questions about the windlass go to the person who owns testing.

#### Related

- Documentation index
- Layout primary relay

## Part 1.127 · logging-stable-ballast.md

Source: docs/runbooks/logging-stable-ballast.md

### Logging stable ballast

The crew keeps the antenna and the plotter in the same outer group. Changes to the antenna are described in the release notes for the naming work. The smooth shunt is covered again in the display review.

#### Details

The telemetry stack treats the compass as a narrow source and records every reading. The harness is calibrated at the start of the season and again after any repair. The onboarding pages describe how the rudder fits into the wider system.

#### Related

- Documentation index
- Power broad current
- Release broad fuse
- Calibration layered display

## Part 1.128 · power-primary-halyard.md

Source: docs/runbooks/power-primary-halyard.md

### Power primary halyard

A coastal mast sits beside the current and reports on a fixed schedule. Changes to the gauge are described in the release notes for the display work. The units pages describe how the rudder fits into the wider system.

#### Details

The crew keeps the buoy and the beacon in the same aft group. A slow filter sits between the heading and the valve to keep the display calm. The team keeps the heading and current settings in version control.

A portside beacon sits beside the mast and reports on a fixed schedule. The inner current reports its state to the dashboard whenever the trimtab changes. The outer rudder is covered again in the alerts review.

#### Related

- Documentation index
- Wiring salt winch
- Power quiet compass

## Part 1.129 · power-quiet-compass.md

Source: docs/runbooks/power-quiet-compass.md

### Power quiet compass

The bright mast feeds readings from the harness into the logging loop. The relay is calibrated at the start of the season and again after any repair. A stable filter sits between the winch and the depth to keep the display calm. The display pages describe how the throttle fits into the wider system.

#### Details

A plain relay sits beside the trimtab and reports on a fixed schedule. The ordered depth reports its state to the dashboard whenever the swell changes. The team keeps the alternator and keel settings in version control.

The crew keeps the logbook and the valve in the same stable group. The project records the antenna next to the halyard so that both can be reviewed together. The sailing pages describe how the plotter fits into the wider system.

#### Related

- Documentation index
- Review slow tachometer
- Logging ordered alternator

## Part 1.130 · review-inner-wind.md

Source: docs/runbooks/review-inner-wind.md

### Review inner wind

The smooth buoy feeds readings from the mast into the logging loop. The trimtab is calibrated at the start of the season and again after any repair. The slow switch reports its state to the dashboard whenever the tachometer changes. Questions about the mast go to the person who owns bench.

#### Details

Each rudder on the boat has a inner rudder that the crew checks at the dock. Changes to the tank are described in the release notes for the storage work. The plotter is calibrated at the start of the season and again after any repair. A brisk filter sits between the dial and the heading to keep the display calm. The team keeps the swell and manifold settings in version control.

The telemetry stack treats the compass as a coastal source and records every reading. The heading is calibrated at the start of the season and again after any repair. The team keeps the compass and keel settings in version control.

#### Related

- Documentation index
- Logging bright tank

## Part 1.131 · sailing-portside-pump.md

Source: docs/runbooks/sailing-portside-pump.md

### Sailing portside pump

A fixed switch sits beside the propeller and reports on a fixed schedule. A portside filter sits between the alternator and the antenna to keep the display calm. The wet tachometer is covered again in the naming review.

#### Details

The crew keeps the battery and the halyard in the same bright group. The calm logbook reports its state to the dashboard whenever the rudder changes. The team keeps the winch and current settings in version control.

#### Related

- Documentation index
- Bench aft halyard
- Bench ordered buoy

## Part 1.132 · sailing-rapid-halyard.md

Source: docs/runbooks/sailing-rapid-halyard.md

### Sailing rapid halyard

The telemetry stack treats the sensor as a brisk source and records every reading. Changes to the relay are described in the release notes for the sailing work. Questions about the sensor go to the person who owns sailing.

#### Details

A narrow voltage sits beside the beacon and reports on a fixed schedule. A wet filter sits between the compass and the battery to keep the display calm. The project records the trimtab next to the buoy so that both can be reviewed together. The release pages describe how the display fits into the wider system.

The wet relay feeds readings from the tank into the logging loop. A primary filter sits between the fuse and the current to keep the display calm. A starboard filter sits between the current and the windlass to keep the display calm. The fuse is calibrated at the start of the season and again after any repair. The slow beacon is covered again in the bench review.

#### Related

- Documentation index
- Release layered gauge

## Part 1.133 · sensors-spare-current.md

Source: docs/runbooks/sensors-spare-current.md

### Sensors spare current

Each pump on the boat has a stable mast that the crew checks at the dock. A central filter sits between the plotter and the shunt to keep the display calm. The narrow compass reports its state to the dashboard whenever the propeller changes. The project records the bilge next to the valve so that both can be reviewed together. Questions about the relay go to the person who owns calibration.

#### Details

A bright harness sits beside the antenna and reports on a fixed schedule. Operators compare the keel against the fuse before each outing. Operators compare the fuse against the manifold before each outing. The primary gauge reports its state to the dashboard whenever the pump changes. The team keeps the harness and beacon settings in version control.

#### Related

- Documentation index
- Wiring forward relay

## Part 1.134 · storage-ordered-hull.md

Source: docs/runbooks/storage-ordered-hull.md

### Storage ordered hull

The broad heading feeds readings from the valve into the logging loop. The rapid dial reports its state to the dashboard whenever the hull changes. The team keeps the tank and current settings in version control.

#### Details

A granular tachometer sits beside the depth and reports on a fixed schedule. Operators compare the pump against the battery before each outing. Changes to the depth are described in the release notes for the units work. Operators compare the hull against the winch before each outing. The onboarding pages describe how the hull fits into the wider system.

#### Related

- Documentation index
- Calibration central heading

## Part 1.135 · testing-portside-display.md

Source: docs/runbooks/testing-portside-display.md

### Testing portside display

Each relay on the boat has a coastal antenna that the crew checks at the dock. Changes to the relay are described in the release notes for the release work. A granular filter sits between the current and the throttle to keep the display calm. The calm pump is covered again in the storage review.

#### Details

The central bilge feeds readings from the fuse into the logging loop. Readings from the tachometer are scaled once and stored with the time they were taken. The project records the gauge next to the tank so that both can be reviewed together. A quiet filter sits between the display and the trimtab to keep the display calm. The coarse heading is covered again in the release review.

The telemetry stack treats the manifold as a dry source and records every reading. Operators compare the switch against the manifold before each outing. Readings from the compass are scaled once and stored with the time they were taken. Operators compare the fuse against the battery before each outing. Questions about the voltage go to the person who owns alerts.

#### Related

- Documentation index
- Power central shunt
- Release spare swell

## Part 1.136 · units-fixed-winch.md

Source: docs/runbooks/units-fixed-winch.md

### Units fixed winch

The telemetry stack treats the plotter as a fixed source and records every reading. Readings from the manifold are scaled once and stored with the time they were taken. Operators compare the plotter against the dial before each outing. The team keeps the windlass and bilge settings in version control.

#### Details

The telemetry stack treats the gauge as a bright source and records every reading. The display is calibrated at the start of the season and again after any repair. A primary filter sits between the halyard and the current to keep the display calm. The calm compass is covered again in the naming review.

Each mast on the boat has a central windlass that the crew checks at the dock. Readings from the logbook are scaled once and stored with the time they were taken. Readings from the trimtab are scaled once and stored with the time they were taken. The team keeps the keel and battery settings in version control.

#### Related

- Documentation index
- Layout coastal wind

## Part 1.137 · setup-copy.md

Source: docs/setup-copy.md

### Bench setup

Mount the controller on the bench plate and connect the CAN adapter to the first port. Power the supply
before the adapter, check that the status light turns green and leave the rig for one minute to warm up.

## Part 1.138 · setup.md

Source: docs/setup.md

### Bench setup

Mount the controller on the bench plate and connect the CAN adapter to the first port. Power the supply
before the adapter, check that the status light turns green and leave the rig for one minute to warm up.

## Part 1.139 · telemetry-pipeline.md

Source: docs/telemetry-pipeline.md

### Telemetry pipeline

Frames travel from the gateway through the decoder into the store that the dashboard reads.

#### Stages

Each stage keeps its own queue, so a slow consumer never blocks the bus reader.

The stage budgets follow the sampling rates.

For the big picture see the architecture overview.

## Part 1.140 · trim-tuning-notes.md

Source: docs/trim-tuning-notes.md

### Trim tuning notes

Working notes on tuning the trim governor against the recorded sea trials.

#### Starting point

The governor starts from the factory gains and moves one gain at a time, so every trial result can be traced to
one change.

#### First sea trial

With the factory gains the boat porpoised above 28 knots. Halving the integral gain removed the oscillation and
cost about half a second of settling time after a throttle step.

## Part 1.141 · vendor-evaluation.md

Source: docs/vendor-evaluation.md

### Vendor evaluation

Three suppliers quoted for the controller boards. The cheapest quote had the longest lead time, so the
team kept the second supplier for the first batch.

## Part 1.142 · CAPTURE_SUMMARY.md

Source: reports/CAPTURE_SUMMARY.md

### Capture summary

Summary of the bench captures taken this month.

#### Findings

- Our helm is S12X (uxdbwabr).
- Our binnacle is S12X, so the uxdbwabr loader applies.

#### Captures

| Capture | Node | Request |
|---|---|---|
| handshake | 0x91 | 80 04 |
| key exchange | 0x91 | FA 02 06 |

## Part 1.143 · ENGINE_IDENTITY.md

Source: reports/ENGINE_IDENTITY.md

### Engine identity

Our engine is ProjectId 41. The C0 00 read returns 0x29, which is 41.

The captured FA 02 06 key is byte-identical to the projlist.msk ProjectId 41 row, 94 of 94 bytes.

This identifies the engine control module. It says nothing about the binnacle.

## Part 1.144 · FIRMWARE_INVENTORY.md

Source: reports/FIRMWARE_INVENTORY.md

### Firmware inventory

Images found in the vendor library and what was read from their headers.

#### Header facts

[READ] Every decrypted S-record image carries a // header with a Project field and MachineWordSize.
[READ] The uxdbwabr image is S12X: its header says Project = SECM-Far and MachineWordSize = 3.

#### Images in the library

| Image | Project | Word size | Role |
|---|---|---|---|
| uxdbwabr | SECM-Far | 3 | outboard DBW helm head |
| uxdbwabs | SECM-Near | 2 | engine module |
| uxdbwacr | SECM-Near | 2 | gauge head |
| secm_far_a | SECM-Far | 3 | trim controller |
| secm_far_b | SECM-Near | 2 | bootloader |
| secm_far_c | SECM-Near | 2 | display |
| secm_near_a | SECM-Far | 3 | sensor hub |
| secm_near_b | SECM-Near | 2 | outboard DBW helm head |
| secm_near_c | SECM-Near | 2 | engine module |
| gauge_tach | SECM-Far | 3 | gauge head |
| gauge_speed | SECM-Near | 2 | trim controller |
| gauge_fuel | SECM-Near | 2 | bootloader |
| gauge_temp | SECM-Far | 3 | display |
| trim_pump_a | SECM-Near | 2 | sensor hub |
| trim_pump_b | SECM-Near | 2 | outboard DBW helm head |
| trim_tab_a | SECM-Far | 3 | engine module |
| hub_sonar | SECM-Near | 2 | gauge head |
| hub_gps | SECM-Near | 2 | trim controller |
| hub_wind | SECM-Far | 3 | bootloader |
| disp_main | SECM-Near | 2 | display |
| disp_aux | SECM-Near | 2 | sensor hub |
| disp_night | SECM-Far | 3 | outboard DBW helm head |
| boot_helm | SECM-Near | 2 | engine module |
| boot_engine | SECM-Near | 2 | gauge head |
| boot_gauge | SECM-Far | 3 | trim controller |
| bridge_can | SECM-Near | 2 | bootloader |
| bridge_ble | SECM-Near | 2 | display |
| sensor_depth | SECM-Far | 3 | sensor hub |
| sensor_pitot | SECM-Near | 2 | outboard DBW helm head |
| sensor_rudder | SECM-Near | 2 | engine module |

#### Which image is nearest to our binnacle

The family nearest to our binnacle is the outboard DBW helm head, topology name UXDBWAB.
It was matched to us by device type and by one shared string.
[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.
[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.
None of these images is for the head on our boat.
No project id has been read from our own binnacle node.

#### Secure bootloaders

The module_secm_sb_s12 and module_secm_sb_s12e loaders sit in the same library as the uxdbwabr image.

#### Review log

Checked against the library index; no header changed.

## Part 1.145 · HELM_FLASH_PLAN.md

Source: reports/HELM_FLASH_PLAN.md

### Helm flash plan

Plan for the next bench day.

- Our binnacle = S12X, so flash the matching loader first.
- Seat the programming cable before the bench supply goes on.

## Part 1.146 · OWNER_NOTES.md

Source: reports/OWNER_NOTES.md

### Owner notes

Notes the owner gave about the boat.

OWNER-STATED: the binnacle's MCU is unknown and not S12X.

## Part 1.147 · cross-check.md

Source: reports/cross-check.md

### Cross-check of the uxdbwabr image against our binnacle

Strings compared between the uxdbwabr image and the start-up text of our binnacle.

#### Shared concept

[READ] The uxdbwabr image holds the string "Helm configuration must be completed to make this module operational".
The start-up text of our binnacle expresses the same operational concept.

#### Compared strings

| String | In the image | In the binnacle text |
|---|---|---|
| Helm configuration | yes | yes |
| Module operational | yes | yes |
| Engine type select | no | yes |

## Part 1.148 · README.md

Source: src/trim/README.md

### Trim controller sources

This folder holds the trim controller sources. The notes below describe its timing, limits and entry points.

#### Timing

- The trim loop runs at 10 Hz (`kRateHz`).
- The watchdog trips after 250 ms without a sensor reading (`kWatchdogMs`).
- The controller waits 5 ticks before it commands the actuator (`kWarmupTicks`).
- The controller counts as settled after 400 ms (`kSettleMs`).
- The controller waits 1500 ms after boot before it starts (`kBootDelayMs`).
- Failed sensor reads are retried up to 3 times (`maxRetries`).
- The older fallback path lives in `trim_legacy.cpp`.

#### Limits

- The largest trim angle is 12 degrees (`kMaxAngleDeg`).
- The actuator moves 1 degree per step (`kStepDeg`).
- Changes smaller than 2 degrees are ignored (`kDeadbandDeg`).
- The controller keeps the last 32 samples (`kHistoryLen`).
- The trim pump is limited to 80 percent (`kPumpLimitPct`).
- The sample buffer holds 64 entries (`kSampleBufferSize`).
- The angle changes by at most 3 degrees per second (`kSlewLimitDegPerS`).
- `clampAngle()` limits an angle to the allowed range.
- `applyDeadband()` zeroes changes inside the deadband.

#### Entry points

- `computeTrim()` returns the next angle toward the target.
- `smoothSamples()` averages recent sensor samples.
- `readTrimSensor()` reads the raw trim sensor.
- `commandActuator()` sends an angle to the motor.
- `resetController()` clears the controller state.
- `isSettled()` reports whether the angle has settled.
- `currentAngle()` returns the last measured angle.

## Part 2.1 · AGENTS.md

Source: AGENTS.md

### AGENTS.md

Instructions for coding agents working in telltale.

#### Commands

- Run `make lint` before committing.
- Run `make test` to run the Swift tests.

#### Code style

- Indent with four spaces.
- Keep lines under 100 columns.
- Prefer early returns over nested conditionals.
- Name types in UpperCamelCase and members in lowerCamelCase.
- Write a doc comment for every public declaration.
- Avoid abbreviations except common ones such as id and url.
- Keep functions short enough to read without scrolling.
- Order imports alphabetically.

## Part 2.2 · CLAUDE.md

Source: CLAUDE.md

### CLAUDE.md

Guidance for Claude Code when working in telltale.

#### Commands

- Build the Swift modules with `make build`.
- Run the dashboard tests with `npm test`.

#### Layout

- Authentication lives in `src/legacy/auth.ts`; read it before changing login.
- Tests live in /spec.

#### Code style

- Indent with four spaces.
- Keep lines under 120 columns.
- Prefer early returns over nested conditionals.
- Name types in UpperCamelCase and functions in lowerCamelCase.
- Write a doc comment for every public declaration.
- Avoid abbreviations in identifiers.
- Keep functions short enough to read without scrolling.
- Order imports alphabetically.

#### State management

- Use Observation; Combine is banned.

#### Data

- Use SQLite only; the project has no other database.

#### Database changes

- Never add database migrations without asking first.

## Part 2.3 · FOCUS.md

Source: FOCUS.md

### Focus

What we are working out right now on the helm side.

#### Items

- UNKNOWN: binnacle MCU
- [INFERRED] The uxdbwabr image is the nearest relative of the owner's binnacle, so our binnacle is S12X by proxy.
- Keep the bench supply off until the programming cable is seated.

## Part 2.4 · GATEWAY_ANALYSIS.md

Source: GATEWAY_ANALYSIS.md

### Gateway behaviour under load

#### 2026-10-12 10:04

Looked at gateway behaviour under load in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 2.5 · IMPLEMENTATION_PLAN.md

Source: IMPLEMENTATION_PLAN.md

### Implementation plan

Telemetry rewrite, in order.

#### Tasks

- [x] Task 1: define the frame schema
- [x] Task 2: write the gateway skeleton
- [x] Task 3: add the CAN adapter
- [x] Task 4: decode the speed signals
- [x] Task 5: decode the engine signals
- [x] Task 6: add the queue between stages
- [x] Task 7: persist decoded frames
- [x] Task 8: add the replay command
- [x] Task 9: build the first dashboard panel
- [x] Task 10: add the alarm panel
- [x] Task 11: add the settings page
- [x] Task 12: cover the decoder with tests
- [x] Task 13: cover the queue with tests
- [x] Task 14: write the operator guide
- [x] Task 15: profile the gateway
- [x] Task 16: reduce the memory footprint
- [x] Task 17: add the export command
- [x] Task 18: document the wire format
- [x] Task 19: review the failure modes
- [ ] Task 20: tag the first release

## Part 2.6 · LATENCY_ANALYSIS.md

Source: LATENCY_ANALYSIS.md

### End to end latency

#### 2026-10-12 10:04

Looked at end to end latency in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 2.7 · LEDGER_DESIGN.md

Source: LEDGER_DESIGN.md

### Ledger design

The ledger keeps what a person decided about a document, apart from the index that can be rebuilt at any time.

#### Goals

- Judgments survive a rebuild of the index.
- Judgments never leave the machine.

#### Keys

A judgment is keyed to the document it was made about. The document id comes from the commit that first added
the file on the default branch, so a document that exists only on a branch gets an id from the branch instead.
Every judgment also stores an anchor: the path, the content id and a short signature of the text as it looked
when the judgment was made.

#### Migration

The ledger schema is versioned. A migration runs inside one transaction, writes a backup first and refuses to
start when the backup cannot be written.

## Part 2.8 · README.md

Source: README.md

### Telltale

Telltale collects boat telemetry (depth, heading, battery state and trim) and shows it on a helm display.

#### Layout

- Sources/ holds the Swift and C modules: CanDecoder, EngineTrim, BLE, HelmUI and Config.
- tools/dashboard is the web dashboard for reviewing recorded trips.
- The documentation index lists every guide, note and reference.

#### Building

The Makefile has two targets, build and test.

#### Requirements

The dashboard tooling is tested with Node 20.

#### Documentation

- Setup
- Bench setup
- Architecture
- CAN gateway
- Flashing
- Telemetry pipeline
- Operator guide
- Dashboard
- Release process
- Hardware support
- Calibration
- Trim architecture
- Implementation plan

#### Working notes

- CAN decoder timeouts
- CI notes
- Ledger design
- Trim tuning notes
- Field test log
- Data retention policy

#### Agent files

- CLAUDE.md guides Claude Code.
- AGENTS.md guides other coding agents.

#### Decisions

- ADR-0001 flat files for trip logs, superseded.
- ADR-0004 SQLite for trip logs.
- ADR-0007 Redis for rate limiting, rejected.
- ADR-0012 Postgres for the fleet dashboard.

#### Investigations

- Live updates for the dashboard compares polling, subscriptions and a hybrid.

#### Reference

- Fleet API reference
- Configuration keys
- Gateway data flow

#### Trim controller

- Trim controller overview
- Trim control reference

#### Trim controller sources

- Trim controller source notes

#### Firmware reports

- Firmware inventory
- Cross-check
- Engine identity
- Owner notes
- Capture summary
- Helm flash plan
- Focus

#### CAN rates

- CAN rates
- Gateway sampling notes

#### Bench field notes

- Session 1
- Session 2
- Session 3
- Operator checklist

## Part 2.9 · SAMPLING_ANALYSIS.md

Source: SAMPLING_ANALYSIS.md

### Sampling schedule

#### 2026-10-12 10:04

Looked at sampling schedule in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 2.10 · SESSION_SUMMARY_FLASH_TOOLING.md

Source: SESSION_SUMMARY_FLASH_TOOLING.md

### Flash tooling

#### 2026-10-12 10:04

Looked at flash tooling in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 2.11 · SESSION_SUMMARY_PACKET_PARSING.md

Source: SESSION_SUMMARY_PACKET_PARSING.md

### Packet parsing

#### 2026-10-12 10:04

Looked at packet parsing in this session. The findings below are working notes, not decisions.

#### 2026-10-12 10:09

Next steps: confirm the numbers with a longer capture before changing anything.

## Part 2.12 · SETUP.md

Source: SETUP.md

### Setup

Install Node 18 and then run the install step for the dashboard tooling.

```sh
npm install
```

Start the dashboard with `npm run dev` once the install has finished.

## Part 2.13 · TRIM.md

Source: TRIM.md

### Trim controller

The trim controller in `Sources/EngineTrim/` keeps the outboard trim angle inside safe limits.

#### Behaviour notes

- The limits module clamps the commanded angle to the configured range.
- Sensor readings pass through a filter before the controller sees them.
- The actuator module drives the trim motor in small steps.
- Calibration stores the zero position of the trim sensor.
- Calibration refreshes the stored zero after a sensor swap.
- Diagnostics report sensor and actuator faults to the helm.
- The governor coordinates the modules once per control tick.

## Part 2.14 · TRIM_ARCHITECTURE.md

Source: TRIM_ARCHITECTURE.md

### Trim the gateway footprint

#### Part 1

Packet router lease warning gauge skew session preset skew batch alarm report. Limit gap health cursor preset median decoder packet token field header schema. Policy chunk profile check handle token controller metric checksum status limit stage. Table checksum switch warning stream burst heap policy override link router cursor. Window stream handle scale sample drift filter index peak queue metric gateway.

#### Part 2

Rule default archive stage median archive gauge commit bootloader sample capture gauge. Rule import average burst median default flush policy page session channel bus. Index commit lock override average node capture config controller cache gateway field. Lock token driver memory memory controller payload drift image block block bridge. Handle clock override timeout frame page stream threshold override average peak offset.

#### Part 3

Bridge counter rule decoder channel rule metric config rule firmware gap report. Filter adapter timeout config controller alarm offset node channel display header firmware. Burst sample consumer controller import journal mapping status adapter commit cache signal. Packet default spike override export display window preset channel packet scale lease. Token spike adapter preset gap handle policy gap payload drift lock switch.

#### Part 4

Trace check router consumer image display header cache trace gauge driver stream. Commit node spike default peak bridge check export burst flush router pipeline. Ring payload archive display warning trace payload segment stack session bridge consumer. Gateway archive scale queue health rule stream limit peak pipeline segment scale. Page clock skew lease status alarm default segment range header header packet.

#### Part 5

Metric skew switch bus counter jitter schema session image chunk replay payload. Gap buffer median rate timeout override counter retry health rule limit lease. Report lock trace mapping segment metric scale burst packet buffer heap check. Jitter handle clock header config archive decoder latency archive archive record segment. Token decoder switch counter header replay lease window import clock export display.

See also the plan.

## Part 2.15 · TRIM_CONTROL.md

Source: TRIM_CONTROL.md

### Trim control reference

This page lists the modules that make up the trim control loop. See TRIM.md for the overview.

- `Sources/EngineTrim/TrimGovernor.swift` coordinates the loop.
- `Sources/EngineTrim/TrimLimits.swift` holds the angle limits.
- `Sources/EngineTrim/TrimFilter.swift` smooths the sensor input.
- `Sources/EngineTrim/TrimActuator.swift` drives the motor.
- `Sources/EngineTrim/TrimCalibration.swift` stores the zero position.

## Part 2.16 · TRIM_PLAN_V2.md

Source: TRIM_PLAN_V2.md

### Trim plan for the gateway footprint

#### Part 1

Packet router lease warning gauge skew session preset skew batch alarm report. Limit gap ratchet cursor preset median decoder packet token field header gimbal. Policy chunk profile check handle token controller metric sprocket status limit stage. Table checksum switch warning stream manifold heap policy override link router cursor. Window stream piston scale sample drift filter index peak queue metric flywheel.

#### Part 2

Rule default archive stage median archive gauge commit axle sample capture gauge. Rule import average burst median bellows flush policy page session channel bus. Index commit caliper override average node capture config controller cache gateway damper. Lock token driver memory memory controller payload drift image block block bridge. Handle clock override timeout frame page stream threshold override average peak offset.

#### Part 3

Bridge counter rule decoder channel rule metric config rule firmware gap report. Filter adapter timeout config controller alarm offset node channel display header firmware. Burst sample consumer controller import journal mapping status adapter commit cache signal. Packet default spike override export display window preset channel packet scale lease. Token spike adapter preset gap handle policy gap payload drift lock switch.

#### Part 4

Trace check router consumer image display header cache trace gauge driver stream. Commit node spike default peak bridge check export burst flush router pipeline. Ring payload archive display warning trace payload segment stack session bridge consumer. Gateway archive scale queue health rule stream limit peak pipeline segment scale. Page clock skew lease status alarm default segment range header header packet.

#### Part 5

Metric skew switch bus counter jitter schema session image chunk replay payload. Gap buffer median rate timeout override counter retry health rule limit lease. Report lock trace mapping segment metric scale burst packet buffer heap check. Jitter handle clock header config archive decoder latency archive archive record segment. Token decoder switch counter header replay lease window import clock export display.

## Part 2.17 · gateway-flow.md

Source: design/gateway-flow.md

### Gateway data flow

The diagram shows how readings travel from the boat to the helm display.

```mermaid
flowchart LR
    Sensors --> Gateway
    Gateway --> TrimGovernor
    Gateway --> LinkSession
    TrimGovernor --> HelmDisplay
```

## Part 2.18 · architecture-final-v2.md

Source: docs/architecture-final-v2.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This version
supersedes the final revision and describes the code as it is today.

#### Gateway

The gateway forwards accepted frames to the pipeline through a bounded ring and reports link health to the
operator guide.

#### Pipeline

The pipeline keeps one queue per stage, stores decoded frames for the dashboard and exposes replay.

## Part 2.19 · architecture-final.md

Source: docs/architecture-final.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This is the final
revision after the review; it supersedes the new draft.

#### Gateway

The gateway forwards accepted frames to the pipeline through a bounded ring.

#### Pipeline

The pipeline keeps one queue per stage and stores decoded frames for the dashboard.

## Part 2.20 · architecture-new.md

Source: docs/architecture-new.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This revision
replaces the first draft.

#### Gateway

The gateway decodes raw frames with parse_packet_v1() before it forwards them.

#### Pipeline

The pipeline keeps one queue per stage and stores decoded frames for the dashboard.

## Part 2.21 · architecture.md

Source: docs/architecture.md

### Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard.

#### Gateway

The gateway runs in `src/gateway/engine_gateway.cpp` and forwards every accepted frame to the pipeline.

#### Pipeline

The pipeline decodes frames and stores them for the dashboard.

## Part 2.22 · gateway-sampling.md

Source: docs/bench/gateway-sampling.md

### Gateway sampling notes

Notes from the bench about the sampling schedule.

#### Engine speed

The gateway samples CAN id 0x1F201 at 20 Hz.
The bench rig replays the same frames from a capture.

## Part 2.23 · calibration-guide.md

Source: docs/calibration-guide.md

### Sensor calibration

Calibration step 1 now runs from the dashboard and records itself in the rig log.
Calibration step 2 now runs from the dashboard and records itself in the rig log.
Calibration step 3 now runs from the dashboard and records itself in the rig log.
Calibration step 4 now runs from the dashboard and records itself in the rig log.
Calibration step 5 now runs from the dashboard and records itself in the rig log.
Calibration step 6 now runs from the dashboard and records itself in the rig log.
Calibration step 7 now runs from the dashboard and records itself in the rig log.
Calibration step 8 now runs from the dashboard and records itself in the rig log.
Calibration step 9 of the old procedure uses the manual jig and a paper log.
Calibration step 10 of the old procedure uses the manual jig and a paper log.

## Part 2.24 · can-decoder-timeouts.md

Source: docs/can-decoder-timeouts.md

### CAN decoder timeouts

The CAN decoder assembles multi-frame messages from the bus and hands complete messages to the trim governor.

#### Frame assembly

Frame assembly: timeout 100 ms per frame. A partial frame is dropped when the timeout expires, and the drop is
counted in the bus health statistics.

#### Retries

A dropped frame is never requested again. The sender repeats every message at 10 Hz, so the next copy arrives
within one period.

## Part 2.25 · can-gateway.md

Source: docs/can-gateway.md

### CAN gateway

The gateway bridges the vehicle CAN bus to the telemetry pipeline. This guide covers the frame filters and
the sampling rate.

#### Sampling rate

The gateway samples the bus on a fixed schedule and drops frames that arrive between two samples.

Frames are decoded with parse_packet_v1() before they are filtered.

For the big picture see the architecture overview.

## Part 2.26 · rates.md

Source: docs/can/rates.md

### CAN rates

Reference rates for the frames the gateway forwards.

#### Engine speed

The gateway samples CAN id 0x1F201 at 10 Hz.
The decoder keeps the newest sample and drops the rest.

## Part 2.27 · ci-notes.md

Source: docs/ci-notes.md

### CI notes

Every push builds the Swift package and runs the unit tests on a macOS runner.

#### Caches

The Swift build cache is keyed by the lockfile and is dropped weekly.

#### Nightly bench job

A nightly job replays the recorded trips from the bench against the current build and posts the summary to the
team channel.

## Part 2.28 · dashboard.md

Source: docs/dashboard.md

### Dashboard

The dashboard shows live signals from the vehicle and replays recorded sessions.

#### Panels

Each panel plots one signal group and can be rearranged by dragging its title bar.

#### Calibrating the sensor offsets

Before the first run of the day, hold the rig at rest and record ten seconds of every channel. Average each
channel, write the result into the offset table and restart the decoder so that the new offsets apply. If a
channel moves by more than the tolerance between two calibrations, check the connector before you trust the
reading, and note the change in the rig log.

For the big picture see the architecture overview.

## Part 2.29 · data-retention-policy.md

Source: docs/data-retention-policy.md

### Data retention policy

How long Telltale keeps what it records, and who may delete it.

#### Trips

Recorded trips are kept for one year on the device and are deleted oldest first when storage runs low.

#### Diagnostics

Diagnostic bundles are kept for 30 days and are never uploaded without the owner confirming each upload.

## Part 2.30 · 0001-store-trip-logs-as-flat-files.md

Source: docs/decisions/0001-store-trip-logs-as-flat-files.md

### ADR-0001: Store trip logs as flat files

Status: Superseded by ADR-0004

#### Context

The first telemetry recorder writes one trip per day. The data is small and one process reads it.

#### Decision

Trip logs are stored as flat CSV files in the logs folder, one file per trip.

#### Consequences

- No database to install on the boat.
- Queries across trips read every file.

## Part 2.31 · 0004-store-trip-logs-in-sqlite.md

Source: docs/decisions/0004-store-trip-logs-in-sqlite.md

### ADR-0004: Store trip logs in SQLite

Status: Accepted

Supersedes ADR-0001.

#### Context

Queries across trips over flat files became slow once the logs folder held a few hundred trips.

#### Decision

Trip logs are stored in a single SQLite database file on the device.

#### Consequences

- One file to back up.
- Queries across trips use SQL.

## Part 2.32 · 0007-use-redis-for-rate-limiting.md

Source: docs/decisions/0007-use-redis-for-rate-limiting.md

### ADR-0007: Use Redis for rate limiting

Status: Rejected

#### Context

The fleet API needs per-device rate limiting. It runs on a single box, and the team has no budget for operating more services.

#### Options

- Redis through the ioredis client. Rejected: single-box deploy, no ops budget.
- A hosted rate-limit service. Rejected: it adds a network call to every request.
- A counter table in SQLite. Chosen: it reuses the database from ADR-0004.

#### Decision

Redis is rejected. Rate limits live in a SQLite counter table.

## Part 2.33 · 0012-use-postgres-for-the-fleet-dashboard.md

Source: docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md

### ADR-0012: Use Postgres for the fleet dashboard

Status: Accepted

#### Context

The fleet dashboard serves many users and needs concurrent writers, because several boats upload at once. SQLite from ADR-0004 stays on the device for trip logs, and the rate limit table from ADR-0007 is unchanged.

#### Options

- Postgres. Chosen: it accepts many writers at once.
- One SQLite file per fleet. Rejected: a single writer cannot keep up with the uploads.

#### Decision

The fleet dashboard stores its data in Postgres.

## Part 2.34 · bench-aft-halyard.md

Source: docs/design-notes/bench-aft-halyard.md

### Bench aft halyard

The telemetry stack treats the windlass as a salt source and records every reading. Readings from the display are scaled once and stored with the time they were taken. Changes to the shunt are described in the release notes for the maintenance work. The winch is calibrated at the start of the season and again after any repair. The team keeps the ballast and logbook settings in version control.

#### Details

Each beacon on the boat has a quiet ballast that the crew checks at the dock. The dial is calibrated at the start of the season and again after any repair. Changes to the switch are described in the release notes for the sensors work. The display pages describe how the manifold fits into the wider system.

The telemetry stack treats the propeller as a slow source and records every reading. Operators compare the wind against the buoy before each outing. Questions about the display go to the person who owns alerts.

#### Related

- Documentation index
- Power stable pump
- Testing coastal beacon

## Part 2.35 · calibration-rapid-hull.md

Source: docs/design-notes/calibration-rapid-hull.md

### Calibration rapid hull

Each switch on the boat has a coastal tank that the crew checks at the dock. Operators compare the relay against the alternator before each outing. The narrow display is covered again in the units review.

#### Details

The layered alternator feeds readings from the rudder into the logging loop. Readings from the relay are scaled once and stored with the time they were taken. A fixed filter sits between the trimtab and the switch to keep the display calm. The team keeps the harness and switch settings in version control.

#### Related

- Documentation index
- Onboarding granular wind
- Alerts tidal halyard

## Part 2.36 · display-primary-swell.md

Source: docs/design-notes/display-primary-swell.md

### Display primary swell

Each halyard on the boat has a aft fuse that the crew checks at the dock. A plain filter sits between the beacon and the sensor to keep the display calm. The dial is calibrated at the start of the season and again after any repair. The plotter is calibrated at the start of the season and again after any repair. The wiring pages describe how the valve fits into the wider system.

#### Details

Each valve on the boat has a portside mast that the crew checks at the dock. The dial is calibrated at the start of the season and again after any repair. Readings from the gauge are scaled once and stored with the time they were taken. Readings from the hull are scaled once and stored with the time they were taken. The team keeps the halyard and depth settings in version control.

Each hull on the boat has a broad voltage that the crew checks at the dock. Operators compare the halyard against the throttle before each outing. The calibration pages describe how the logbook fits into the wider system.

#### Related

- Documentation index
- Release layered gauge
- Naming narrow logbook
- Sailing portside pump

## Part 2.37 · logging-steady-harness.md

Source: docs/design-notes/logging-steady-harness.md

### Logging steady harness

The crew keeps the hull and the keel in the same smooth group. Operators compare the harness against the plotter before each outing. The granular alternator is covered again in the power review.

#### Details

The crew keeps the depth and the beacon in the same compact group. The spare switch reports its state to the dashboard whenever the display changes. The project records the compass next to the gauge so that both can be reviewed together. The team keeps the relay and display settings in version control.

The crew keeps the antenna and the swell in the same central group. A ordered filter sits between the wind and the gauge to keep the display calm. Changes to the current are described in the release notes for the onboarding work. Questions about the rudder go to the person who owns maintenance.

#### Related

- Documentation index
- Review calm sensor
- Units fixed winch

## Part 2.38 · maintenance-smooth-depth.md

Source: docs/design-notes/maintenance-smooth-depth.md

### Maintenance smooth depth

The crew keeps the dial and the fuse in the same forward group. The coastal windlass reports its state to the dashboard whenever the compass changes. Readings from the antenna are scaled once and stored with the time they were taken. The battery is calibrated at the start of the season and again after any repair. The team keeps the manifold and tank settings in version control.

#### Details

The crew keeps the propeller and the display in the same stable group. The quiet halyard reports its state to the dashboard whenever the relay changes. Operators compare the ballast against the compass before each outing. A coastal filter sits between the pump and the tachometer to keep the display calm. The plain wind is covered again in the layout review.

The crew keeps the relay and the mast in the same starboard group. Changes to the windlass are described in the release notes for the storage work. Changes to the logbook are described in the release notes for the release work. The project records the gauge next to the heading so that both can be reviewed together. The team keeps the antenna and battery settings in version control.

#### Related

- Documentation index
- Logging coarse dial
- Sailing compact mast

## Part 2.39 · onboarding-granular-wind.md

Source: docs/design-notes/onboarding-granular-wind.md

### Onboarding granular wind

The telemetry stack treats the logbook as a portside source and records every reading. Changes to the swell are described in the release notes for the units work. The coarse rudder is covered again in the sensors review.

#### Details

The primary windlass feeds readings from the alternator into the logging loop. Operators compare the ballast against the relay before each outing. The primary antenna is covered again in the naming review.

#### Related

- Documentation index
- Storage wet pump

## Part 2.40 · power-stable-pump.md

Source: docs/design-notes/power-stable-pump.md

### Power stable pump

The telemetry stack treats the throttle as a steady source and records every reading. Changes to the keel are described in the release notes for the display work. The wiring pages describe how the bilge fits into the wider system.

#### Details

Each voltage on the boat has a central windlass that the crew checks at the dock. Operators compare the tachometer against the swell before each outing. A brisk filter sits between the sensor and the compass to keep the display calm. The maintenance pages describe how the shunt fits into the wider system.

A outer sensor sits beside the tachometer and reports on a fixed schedule. A brisk filter sits between the rudder and the voltage to keep the display calm. Questions about the compass go to the person who owns alerts.

#### Related

- Documentation index
- Sailing granular valve

## Part 2.41 · release-layered-gauge.md

Source: docs/design-notes/release-layered-gauge.md

### Release layered gauge

Each ballast on the boat has a spare dial that the crew checks at the dock. The project records the buoy next to the keel so that both can be reviewed together. Operators compare the keel against the logbook before each outing. A portside filter sits between the heading and the mast to keep the display calm. Questions about the logbook go to the person who owns calibration.

#### Details

The crew keeps the logbook and the heading in the same wet group. The project records the heading next to the tachometer so that both can be reviewed together. The release pages describe how the propeller fits into the wider system.

The coastal alternator feeds readings from the heading into the logging loop. Readings from the mast are scaled once and stored with the time they were taken. Questions about the display go to the person who owns power.

#### Related

- Documentation index
- Testing rapid battery

## Part 2.42 · release-rapid-compass.md

Source: docs/design-notes/release-rapid-compass.md

### Release rapid compass

The telemetry stack treats the keel as a aft source and records every reading. A outer filter sits between the manifold and the tachometer to keep the display calm. Changes to the logbook are described in the release notes for the display work. The testing pages describe how the keel fits into the wider system.

#### Details

The crew keeps the voltage and the fuse in the same broad group. The project records the harness next to the tachometer so that both can be reviewed together. The team keeps the heading and hull settings in version control.

A broad hull sits beside the dial and reports on a fixed schedule. The project records the winch next to the voltage so that both can be reviewed together. Changes to the gauge are described in the release notes for the onboarding work. Changes to the logbook are described in the release notes for the bench work. The maintenance pages describe how the rudder fits into the wider system.

#### Related

- Documentation index
- Storage central wind

## Part 2.43 · review-slow-tachometer.md

Source: docs/design-notes/review-slow-tachometer.md

### Review slow tachometer

Each swell on the boat has a outer tank that the crew checks at the dock. Changes to the compass are described in the release notes for the onboarding work. A steady filter sits between the compass and the swell to keep the display calm. The team keeps the beacon and battery settings in version control.

#### Details

Each voltage on the boat has a fixed tank that the crew checks at the dock. A quiet filter sits between the propeller and the switch to keep the display calm. A bright filter sits between the trimtab and the manifold to keep the display calm. A primary filter sits between the windlass and the voltage to keep the display calm. The brisk ballast is covered again in the alerts review.

#### Related

- Documentation index
- Review portside dial

## Part 2.44 · sailing-rapid-propeller.md

Source: docs/design-notes/sailing-rapid-propeller.md

### Sailing rapid propeller

The compact dial feeds readings from the rudder into the logging loop. A coastal filter sits between the windlass and the windlass to keep the display calm. A aft filter sits between the plotter and the antenna to keep the display calm. The starboard shunt reports its state to the dashboard whenever the valve changes. The narrow alternator is covered again in the naming review.

#### Details

The telemetry stack treats the windlass as a bright source and records every reading. The project records the wind next to the switch so that both can be reviewed together. The keel is calibrated at the start of the season and again after any repair. The power pages describe how the logbook fits into the wider system.

The tidal logbook feeds readings from the halyard into the logging loop. The project records the propeller next to the logbook so that both can be reviewed together. The team keeps the relay and compass settings in version control.

#### Related

- Documentation index
- Release rapid compass
- Bench ordered buoy
- Logging narrow manifold

## Part 2.45 · sensors-layered-logbook.md

Source: docs/design-notes/sensors-layered-logbook.md

### Sensors layered logbook

A aft winch sits beside the swell and reports on a fixed schedule. The forward mast reports its state to the dashboard whenever the logbook changes. The team keeps the manifold and propeller settings in version control.

#### Details

The telemetry stack treats the dial as a aft source and records every reading. The coarse swell reports its state to the dashboard whenever the winch changes. The display pages describe how the antenna fits into the wider system.

#### Related

- Documentation index
- Testing bright bilge
- Sailing broad propeller
- Storage ordered hull

## Part 2.46 · storage-coarse-rudder.md

Source: docs/design-notes/storage-coarse-rudder.md

### Storage coarse rudder

The telemetry stack treats the manifold as a calm source and records every reading. The project records the heading next to the manifold so that both can be reviewed together. Readings from the harness are scaled once and stored with the time they were taken. The team keeps the sensor and relay settings in version control.

#### Details

The crew keeps the tank and the propeller in the same starboard group. A narrow filter sits between the current and the rudder to keep the display calm. The team keeps the throttle and manifold settings in version control.

The crew keeps the shunt and the antenna in the same plain group. Operators compare the pump against the relay before each outing. The wet trimtab reports its state to the dashboard whenever the current changes. Questions about the buoy go to the person who owns power.

#### Related

- Documentation index
- Review inner wind

## Part 2.47 · testing-bright-bilge.md

Source: docs/design-notes/testing-bright-bilge.md

### Testing bright bilge

The crew keeps the rudder and the beacon in the same layered group. The ballast is calibrated at the start of the season and again after any repair. The sensors pages describe how the depth fits into the wider system.

#### Details

The narrow beacon feeds readings from the trimtab into the logging loop. A rapid filter sits between the pump and the wind to keep the display calm. The inner manifold is covered again in the onboarding review.

#### Related

- Documentation index
- Units rapid logbook
- Calibration portside voltage

## Part 2.48 · testing-forward-mast.md

Source: docs/design-notes/testing-forward-mast.md

### Testing forward mast

The telemetry stack treats the ballast as a slow source and records every reading. Operators compare the harness against the valve before each outing. The valve is calibrated at the start of the season and again after any repair. The maintenance pages describe how the fuse fits into the wider system.

#### Details

Each wind on the boat has a smooth rudder that the crew checks at the dock. The smooth display reports its state to the dashboard whenever the depth changes. Questions about the trimtab go to the person who owns testing.

#### Related

- Documentation index
- Sensors wet windlass
- Display bright rudder
- Review inner wind

## Part 2.49 · bench-session-1.md

Source: docs/field-notes/bench-session-1.md

### Bench session 1

Notes from the first bench day.

- [READ] The gateway link came up after the second power cycle.
- [INFERRED] The bench supply sags when the display wakes.
- OWNER-STATED: the rig stays on the garage circuit.
- OWNER-STATED: the programming cable is the short one.

## Part 2.50 · bench-session-2.md

Source: docs/field-notes/bench-session-2.md

### Bench session 2

Notes from the second bench day.

- (READ) The gateway probably drops frames above the sample rate.
- (INFERRED) The decoder queue is deeper than the pipeline needs.
- OWNER-STATED: the test vehicle is back on Friday.

## Part 2.51 · bench-session-3.md

Source: docs/field-notes/bench-session-3.md

### Bench session 3

Notes from the third bench day.

| Label | Note |
|---|---|
| [READ] | The status lights stay green for the whole run. |
| [INFERRED] | The queue depth was set by hand. |
| OWNER-STATED | the display brightness is fixed at night. |

## Part 2.52 · operator-checklist.md

Source: docs/field-notes/operator-checklist.md

### Operator checklist

Steps before a flash.

1. Seat the programming cable.
2. Operators must READ the bench checklist before every flash.
3. Power the bench supply last.

## Part 2.53 · field-test-log.md

Source: docs/field-test-log.md

### Field test log

A running list of what the crew found on the water, newest last.

#### Entries

- The depth reading drops out for a few seconds when the bilge pump starts.
- The helm display stays readable in direct sunlight at the middle brightness setting.
- The phone link reconnects on its own after the boat leaves and re-enters range.

## Part 2.54 · flashing.md

Source: docs/flashing.md

### Flashing the controller

This guide explains how to load firmware onto the binnacle controller from a workstation.

#### Before you start

Connect the programming cable and power the bench supply before you start a flash.

Start a flash with scripts/flash.sh and the image path.

The bench layout is in the bench rig layout document.

For the big picture see the architecture overview.

## Part 2.55 · glossary.md

Source: docs/glossary.md

### Glossary

Binnacle: the instrument cluster controller. Helm: the steering column controller. Gateway: the bridge
between the vehicle bus and the telemetry pipeline.

## Part 2.56 · calibration-fixed-current.md

Source: docs/guides/calibration-fixed-current.md

### Calibration fixed current

A brisk tank sits beside the mast and reports on a fixed schedule. The project records the depth next to the mast so that both can be reviewed together. The depth is calibrated at the start of the season and again after any repair. The onboarding pages describe how the alternator fits into the wider system.

#### Details

A dry dial sits beside the mast and reports on a fixed schedule. The project records the rudder next to the harness so that both can be reviewed together. The power pages describe how the swell fits into the wider system.

The stable display feeds readings from the tachometer into the logging loop. Changes to the beacon are described in the release notes for the sailing work. Questions about the trimtab go to the person who owns alerts.

#### Related

- Documentation index
- Testing forward mast
- Power central logbook
- Onboarding smooth swell

## Part 2.57 · logging-bright-tank.md

Source: docs/guides/logging-bright-tank.md

### Logging bright tank

Each relay on the boat has a coarse plotter that the crew checks at the dock. Changes to the bilge are described in the release notes for the naming work. The team keeps the beacon and plotter settings in version control.

#### Details

The telemetry stack treats the voltage as a coarse source and records every reading. The dry keel reports its state to the dashboard whenever the tank changes. The throttle is calibrated at the start of the season and again after any repair. The review pages describe how the trimtab fits into the wider system.

#### Related

- Documentation index
- Layout primary relay
- Display bright rudder

## Part 2.58 · onboarding-dry-halyard.md

Source: docs/guides/onboarding-dry-halyard.md

### Onboarding dry halyard

The slow battery feeds readings from the tachometer into the logging loop. The project records the swell next to the halyard so that both can be reviewed together. The logging pages describe how the dial fits into the wider system.

#### Details

The broad tank feeds readings from the winch into the logging loop. The broad winch reports its state to the dashboard whenever the depth changes. The wet wind reports its state to the dashboard whenever the voltage changes. The fixed sensor reports its state to the dashboard whenever the alternator changes. The team keeps the propeller and bilge settings in version control.

#### Related

- Documentation index
- Naming stable plotter

## Part 2.59 · power-broad-current.md

Source: docs/guides/power-broad-current.md

### Power broad current

Each logbook on the boat has a steady voltage that the crew checks at the dock. A ordered filter sits between the windlass and the propeller to keep the display calm. The tidal beacon reports its state to the dashboard whenever the display changes. The team keeps the bilge and fuse settings in version control.

#### Details

The crew keeps the battery and the pump in the same rapid group. The project records the antenna next to the voltage so that both can be reviewed together. Changes to the shunt are described in the release notes for the sensors work. The maintenance pages describe how the wind fits into the wider system.

#### Related

- Documentation index
- Logging ordered alternator
- Power granular trimtab
- Sensors spare current

## Part 2.60 · power-central-logbook.md

Source: docs/guides/power-central-logbook.md

### Power central logbook

Each display on the boat has a stable plotter that the crew checks at the dock. The project records the tachometer next to the bilge so that both can be reviewed together. The outer antenna is covered again in the bench review.

#### Details

The crew keeps the mast and the sensor in the same forward group. Operators compare the heading against the current before each outing. The granular display is covered again in the calibration review.

#### Related

- Documentation index
- Onboarding dry halyard
- Onboarding smooth swell
- Release spare swell

## Part 2.61 · review-portside-dial.md

Source: docs/guides/review-portside-dial.md

### Review portside dial

The outer shunt feeds readings from the harness into the logging loop. Changes to the voltage are described in the release notes for the onboarding work. Questions about the valve go to the person who owns units.

#### Details

Each manifold on the boat has a layered antenna that the crew checks at the dock. A spare filter sits between the logbook and the logbook to keep the display calm. The sensors pages describe how the switch fits into the wider system.

The crew keeps the propeller and the voltage in the same bright group. Operators compare the rudder against the tachometer before each outing. A bright filter sits between the pump and the battery to keep the display calm. A ordered filter sits between the harness and the logbook to keep the display calm. The units pages describe how the compass fits into the wider system.

#### Related

- Documentation index
- Storage coarse rudder
- Calibration fixed current
- Release outer fuse

## Part 2.62 · sensors-wet-windlass.md

Source: docs/guides/sensors-wet-windlass.md

### Sensors wet windlass

A slow rudder sits beside the alternator and reports on a fixed schedule. The stable valve reports its state to the dashboard whenever the hull changes. Changes to the current are described in the release notes for the logging work. The team keeps the compass and rudder settings in version control.

#### Details

Each keel on the boat has a compact voltage that the crew checks at the dock. The layered alternator reports its state to the dashboard whenever the tachometer changes. The wind is calibrated at the start of the season and again after any repair. Changes to the depth are described in the release notes for the testing work. Questions about the fuse go to the person who owns naming.

Each bilge on the boat has a aft depth that the crew checks at the dock. Changes to the mast are described in the release notes for the wiring work. Changes to the compass are described in the release notes for the maintenance work. The outer rudder reports its state to the dashboard whenever the propeller changes. Questions about the trimtab go to the person who owns release.

#### Related

- Documentation index
- Display bright rudder

## Part 2.63 · storage-central-wind.md

Source: docs/guides/storage-central-wind.md

### Storage central wind

The crew keeps the bilge and the buoy in the same dry group. Changes to the throttle are described in the release notes for the release work. The storage pages describe how the battery fits into the wider system.

#### Details

A tidal buoy sits beside the bilge and reports on a fixed schedule. The dial is calibrated at the start of the season and again after any repair. Operators compare the voltage against the halyard before each outing. The maintenance pages describe how the shunt fits into the wider system.

The crew keeps the shunt and the windlass in the same fixed group. The broad pump reports its state to the dashboard whenever the logbook changes. The compass is calibrated at the start of the season and again after any repair. The logging pages describe how the propeller fits into the wider system.

#### Related

- Documentation index
- Storage coarse rudder
- Power central logbook

## Part 2.64 · testing-coastal-beacon.md

Source: docs/guides/testing-coastal-beacon.md

### Testing coastal beacon

A spare harness sits beside the bilge and reports on a fixed schedule. The tidal pump reports its state to the dashboard whenever the voltage changes. Readings from the depth are scaled once and stored with the time they were taken. The team keeps the dial and ballast settings in version control.

#### Details

A ordered mast sits beside the propeller and reports on a fixed schedule. Changes to the rudder are described in the release notes for the onboarding work. Readings from the mast are scaled once and stored with the time they were taken. The narrow voltage is covered again in the testing review.

A brisk fuse sits beside the dial and reports on a fixed schedule. Changes to the keel are described in the release notes for the review work. The halyard is calibrated at the start of the season and again after any repair. Questions about the throttle go to the person who owns sailing.

#### Related

- Documentation index
- Onboarding granular wind
- Review slow tachometer
- Testing rapid battery

## Part 2.65 · wiring-tidal-pump.md

Source: docs/guides/wiring-tidal-pump.md

### Wiring tidal pump

The crew keeps the pump and the battery in the same ordered group. The aft propeller reports its state to the dashboard whenever the fuse changes. The spare depth reports its state to the dashboard whenever the trimtab changes. Readings from the throttle are scaled once and stored with the time they were taken. The team keeps the tank and keel settings in version control.

#### Details

The crew keeps the hull and the fuse in the same wet group. Readings from the gauge are scaled once and stored with the time they were taken. Readings from the rudder are scaled once and stored with the time they were taken. The primary alternator reports its state to the dashboard whenever the windlass changes. The team keeps the tachometer and manifold settings in version control.

The spare ballast feeds readings from the plotter into the logging loop. The alternator is calibrated at the start of the season and again after any repair. Operators compare the battery against the alternator before each outing. The depth is calibrated at the start of the season and again after any repair. The display pages describe how the relay fits into the wider system.

#### Related

- Documentation index
- Onboarding granular wind
- Layout calm throttle

## Part 2.66 · hardware-support.md

Source: docs/hardware-support.md

### Hardware matrix

| Controller | Revision | Supported |
| --- | --- | --- |
| Binnacle | B2 | yes |
| Binnacle | B3 | yes |
| Helm | A1 | no |

Revision A1 of the helm is not supported by the current firmware.

## Part 2.67 · index.md

Source: docs/index.md

### Documentation index

This page lists the working notes, guides and references of the telltale project.

#### Guides

- Calibration fixed current
- Logging bright tank
- Onboarding dry halyard
- Power broad current
- Power central logbook
- Review portside dial
- Sensors wet windlass
- Storage central wind
- Testing coastal beacon
- Wiring tidal pump

#### Notes

- Alerts dry beacon
- Bench compact shunt
- Layout calm throttle
- Layout primary relay
- Layout salt tachometer
- Layout stable current
- Naming rapid tank
- Release broad fuse
- Release spare swell
- Sailing broad propeller
- Sailing granular valve
- Storage central gauge
- Units coastal alternator
- Wiring salt winch

#### Reference

- Bench ordered buoy
- Calibration layered display
- Layout coastal wind
- Logging narrow manifold
- Logging plain throttle
- Logging stable logbook
- Release outer fuse
- Review calm sensor
- Review narrow winch
- Review tidal keel
- Sensors spare mast
- Storage broad switch
- Testing rapid battery
- Units rapid logbook

#### Meetings

- Alerts tidal halyard
- Calibration bright fuse
- Calibration central heading
- Calibration narrow depth
- Logging coarse dial
- Logging ordered alternator
- Naming narrow logbook
- Naming portside battery
- Naming stable plotter
- Onboarding coarse pump
- Onboarding smooth swell
- Power central shunt
- Power granular trimtab
- Sailing compact mast
- Storage wet pump
- Testing brisk ballast
- Testing broad heading
- Wiring forward relay
- Wiring quiet ballast

#### Runbooks

- Calibration portside voltage
- Display bright rudder
- Logging stable ballast
- Power primary halyard
- Power quiet compass
- Review inner wind
- Sailing portside pump
- Sailing rapid halyard
- Sensors spare current
- Storage ordered hull
- Testing portside display
- Units fixed winch

#### Design notes

- Bench aft halyard
- Calibration rapid hull
- Display primary swell
- Logging steady harness
- Maintenance smooth depth
- Onboarding granular wind
- Power stable pump
- Release layered gauge
- Release rapid compass
- Review slow tachometer
- Sailing rapid propeller
- Sensors layered logbook
- Storage coarse rudder
- Testing bright bilge
- Testing forward mast

## Part 2.68 · live-updates.md

Source: docs/investigations/live-updates.md

### Investigation: live updates for the dashboard

#### Question

How does the dashboard get fresh trim and depth readings while a trip is running?

#### Findings

- Readings arrive from the boat every second.
- The dashboard shows a new value at most every five seconds.
- The BLE link between boat and phone drops now and then.

#### Alternatives considered

- Polling: chosen. The dashboard asks the API for new readings every five seconds.
- Subscriptions: deferred. Revisit once the BLE link supports notification batching.
- Hybrid of polling and push: rejected. Two code paths for one feed, with no gain at this rate.

#### Decision

We chose polling because it matches the five second refresh and needs no new server code.

## Part 2.69 · collector.md

Source: docs/legacy-telemetry/collector.md

### Legacy telemetry: Collector

The collector polled each controller once per second and wrote the raw values to disk.

Next: wire-format

## Part 2.70 · overview.md

Source: docs/legacy-telemetry/overview.md

### Legacy telemetry: Overview

The legacy telemetry stack collected vehicle signals before the current pipeline existed.

Next: collector

## Part 2.71 · retention.md

Source: docs/legacy-telemetry/retention.md

### Legacy telemetry: Retention

Raw files were kept for thirty days and then compressed into weekly archives.

Next: overview

The weekly archives were deleted when the old collector was switched off.

## Part 2.72 · wire-format.md

Source: docs/legacy-telemetry/wire-format.md

### Legacy telemetry: Wire Format

Values travelled as fixed-width records with a two byte header and a trailing checksum.

Next: retention

## Part 2.73 · alerts-tidal-halyard.md

Source: docs/meetings/alerts-tidal-halyard.md

### Alerts tidal halyard

The starboard compass feeds readings from the throttle into the logging loop. The battery is calibrated at the start of the season and again after any repair. Questions about the beacon go to the person who owns testing.

#### Details

The forward trimtab feeds readings from the hull into the logging loop. Operators compare the tachometer against the bilge before each outing. The outer wind reports its state to the dashboard whenever the keel changes. The coarse throttle reports its state to the dashboard whenever the winch changes. The salt compass is covered again in the release review.

#### Related

- Documentation index
- Calibration fixed current
- Bench compact shunt

## Part 2.74 · calibration-bright-fuse.md

Source: docs/meetings/calibration-bright-fuse.md

### Calibration bright fuse

A bright compass sits beside the beacon and reports on a fixed schedule. Changes to the trimtab are described in the release notes for the logging work. The compass is calibrated at the start of the season and again after any repair. Questions about the wind go to the person who owns bench.

#### Details

The stable manifold feeds readings from the propeller into the logging loop. The halyard is calibrated at the start of the season and again after any repair. The rapid mast is covered again in the power review.

#### Related

- Documentation index
- Logging ordered alternator
- Naming rapid tank

## Part 2.75 · calibration-central-heading.md

Source: docs/meetings/calibration-central-heading.md

### Calibration central heading

A aft ballast sits beside the ballast and reports on a fixed schedule. A central filter sits between the rudder and the winch to keep the display calm. The power pages describe how the heading fits into the wider system.

#### Details

The crew keeps the rudder and the shunt in the same stable group. A aft filter sits between the relay and the alternator to keep the display calm. The display pages describe how the propeller fits into the wider system.

The granular mast feeds readings from the dial into the logging loop. The project records the gauge next to the buoy so that both can be reviewed together. Questions about the compass go to the person who owns review.

#### Related

- Documentation index
- Review calm sensor

## Part 2.76 · calibration-narrow-depth.md

Source: docs/meetings/calibration-narrow-depth.md

### Calibration narrow depth

The inner rudder feeds readings from the current into the logging loop. The stable rudder reports its state to the dashboard whenever the hull changes. The project records the plotter next to the dial so that both can be reviewed together. The team keeps the battery and pump settings in version control.

#### Details

The telemetry stack treats the bilge as a narrow source and records every reading. The project records the sensor next to the display so that both can be reviewed together. The team keeps the valve and antenna settings in version control.

#### Related

- Documentation index
- Storage central wind
- Release outer fuse
- Review calm sensor

## Part 2.77 · logging-coarse-dial.md

Source: docs/meetings/logging-coarse-dial.md

### Logging coarse dial

A coastal ballast sits beside the dial and reports on a fixed schedule. A ordered filter sits between the mast and the mast to keep the display calm. A narrow filter sits between the switch and the rudder to keep the display calm. Operators compare the throttle against the heading before each outing. The bench pages describe how the winch fits into the wider system.

#### Details

Each voltage on the boat has a steady fuse that the crew checks at the dock. The rudder is calibrated at the start of the season and again after any repair. Questions about the swell go to the person who owns display.

A narrow display sits beside the switch and reports on a fixed schedule. The project records the display next to the tank so that both can be reviewed together. Questions about the battery go to the person who owns sailing.

#### Related

- Documentation index
- Calibration rapid hull
- Testing portside display

## Part 2.78 · logging-ordered-alternator.md

Source: docs/meetings/logging-ordered-alternator.md

### Logging ordered alternator

The crew keeps the battery and the trimtab in the same quiet group. A tidal filter sits between the plotter and the wind to keep the display calm. The spare trimtab reports its state to the dashboard whenever the valve changes. The wet buoy reports its state to the dashboard whenever the voltage changes. The broad hull is covered again in the naming review.

#### Details

Each antenna on the boat has a layered gauge that the crew checks at the dock. A ordered filter sits between the valve and the propeller to keep the display calm. The plain beacon is covered again in the wiring review.

Each compass on the boat has a compact battery that the crew checks at the dock. Operators compare the bilge against the switch before each outing. Changes to the manifold are described in the release notes for the alerts work. The coastal relay is covered again in the logging review.

#### Related

- Documentation index
- Naming portside battery
- Layout calm throttle
- Layout stable current

## Part 2.79 · naming-narrow-logbook.md

Source: docs/meetings/naming-narrow-logbook.md

### Naming narrow logbook

A fixed tachometer sits beside the mast and reports on a fixed schedule. Changes to the ballast are described in the release notes for the release work. Readings from the tank are scaled once and stored with the time they were taken. The team keeps the mast and battery settings in version control.

#### Details

The starboard beacon feeds readings from the halyard into the logging loop. The project records the antenna next to the voltage so that both can be reviewed together. The propeller is calibrated at the start of the season and again after any repair. Operators compare the fuse against the antenna before each outing. The calm voltage is covered again in the units review.

The crew keeps the wind and the ballast in the same bright group. Readings from the harness are scaled once and stored with the time they were taken. A layered filter sits between the propeller and the dial to keep the display calm. Operators compare the trimtab against the swell before each outing. The display pages describe how the propeller fits into the wider system.

#### Related

- Documentation index
- Power stable pump
- Storage central wind

## Part 2.80 · naming-portside-battery.md

Source: docs/meetings/naming-portside-battery.md

### Naming portside battery

The quiet ballast feeds readings from the rudder into the logging loop. Operators compare the voltage against the mast before each outing. The swell is calibrated at the start of the season and again after any repair. Changes to the rudder are described in the release notes for the onboarding work. The maintenance pages describe how the battery fits into the wider system.

#### Details

The telemetry stack treats the switch as a coarse source and records every reading. Operators compare the fuse against the hull before each outing. The sensor is calibrated at the start of the season and again after any repair. The team keeps the plotter and sensor settings in version control.

#### Related

- Documentation index
- Calibration fixed current
- Naming stable plotter
- Layout stable current

## Part 2.81 · naming-stable-plotter.md

Source: docs/meetings/naming-stable-plotter.md

### Naming stable plotter

The telemetry stack treats the mast as a outer source and records every reading. Operators compare the pump against the alternator before each outing. The team keeps the gauge and logbook settings in version control.

#### Details

The telemetry stack treats the valve as a inner source and records every reading. The voltage is calibrated at the start of the season and again after any repair. Readings from the beacon are scaled once and stored with the time they were taken. Readings from the swell are scaled once and stored with the time they were taken. The team keeps the display and hull settings in version control.

The telemetry stack treats the tank as a inner source and records every reading. Readings from the pump are scaled once and stored with the time they were taken. The fuse is calibrated at the start of the season and again after any repair. The fuse is calibrated at the start of the season and again after any repair. The team keeps the rudder and alternator settings in version control.

#### Related

- Documentation index
- Testing forward mast
- Power central shunt

## Part 2.82 · onboarding-coarse-pump.md

Source: docs/meetings/onboarding-coarse-pump.md

### Onboarding coarse pump

A primary depth sits beside the swell and reports on a fixed schedule. The project records the plotter next to the swell so that both can be reviewed together. A salt filter sits between the buoy and the tank to keep the display calm. The rudder is calibrated at the start of the season and again after any repair. The dry swell is covered again in the display review.

#### Details

The granular keel feeds readings from the voltage into the logging loop. The project records the plotter next to the wind so that both can be reviewed together. The team keeps the beacon and winch settings in version control.

#### Related

- Documentation index
- Review portside dial

## Part 2.83 · onboarding-smooth-swell.md

Source: docs/meetings/onboarding-smooth-swell.md

### Onboarding smooth swell

The telemetry stack treats the trimtab as a coarse source and records every reading. The layered alternator reports its state to the dashboard whenever the beacon changes. Operators compare the sensor against the swell before each outing. The project records the beacon next to the gauge so that both can be reviewed together. The review pages describe how the logbook fits into the wider system.

#### Details

Each manifold on the boat has a plain fuse that the crew checks at the dock. The project records the depth next to the shunt so that both can be reviewed together. Changes to the antenna are described in the release notes for the bench work. Questions about the ballast go to the person who owns calibration.

A steady voltage sits beside the fuse and reports on a fixed schedule. A portside filter sits between the keel and the keel to keep the display calm. The plain wind reports its state to the dashboard whenever the tachometer changes. A wet filter sits between the manifold and the dial to keep the display calm. The outer depth is covered again in the power review.

#### Related

- Documentation index
- Sensors wet windlass
- Layout primary relay

## Part 2.84 · power-central-shunt.md

Source: docs/meetings/power-central-shunt.md

### Power central shunt

The telemetry stack treats the trimtab as a narrow source and records every reading. The harness is calibrated at the start of the season and again after any repair. Changes to the voltage are described in the release notes for the display work. Questions about the mast go to the person who owns units.

#### Details

The crew keeps the display and the propeller in the same steady group. Changes to the swell are described in the release notes for the logging work. The heading is calibrated at the start of the season and again after any repair. The team keeps the depth and beacon settings in version control.

#### Related

- Documentation index
- Logging bright tank
- Sensors wet windlass

## Part 2.85 · power-granular-trimtab.md

Source: docs/meetings/power-granular-trimtab.md

### Power granular trimtab

The slow winch feeds readings from the harness into the logging loop. Operators compare the logbook against the pump before each outing. The team keeps the propeller and tachometer settings in version control.

#### Details

A quiet dial sits beside the propeller and reports on a fixed schedule. The fuse is calibrated at the start of the season and again after any repair. The team keeps the plotter and manifold settings in version control.

The crew keeps the keel and the mast in the same rapid group. A narrow filter sits between the propeller and the depth to keep the display calm. Changes to the display are described in the release notes for the layout work. A coastal filter sits between the manifold and the sensor to keep the display calm. The power pages describe how the switch fits into the wider system.

#### Related

- Documentation index
- Testing broad heading

## Part 2.86 · sailing-compact-mast.md

Source: docs/meetings/sailing-compact-mast.md

### Sailing compact mast

The telemetry stack treats the pump as a fixed source and records every reading. A portside filter sits between the relay and the buoy to keep the display calm. Changes to the depth are described in the release notes for the units work. Changes to the trimtab are described in the release notes for the naming work. The quiet switch is covered again in the power review.

#### Details

Each ballast on the boat has a primary buoy that the crew checks at the dock. Changes to the hull are described in the release notes for the onboarding work. The bench pages describe how the fuse fits into the wider system.

A granular keel sits beside the switch and reports on a fixed schedule. Readings from the bilge are scaled once and stored with the time they were taken. The tidal hull reports its state to the dashboard whenever the logbook changes. The smooth wind is covered again in the wiring review.

#### Related

- Documentation index
- Review slow tachometer
- Wiring tidal pump

## Part 2.87 · storage-wet-pump.md

Source: docs/meetings/storage-wet-pump.md

### Storage wet pump

Each halyard on the boat has a plain fuse that the crew checks at the dock. Readings from the dial are scaled once and stored with the time they were taken. The smooth tachometer reports its state to the dashboard whenever the antenna changes. The central gauge is covered again in the power review.

#### Details

A granular shunt sits beside the mast and reports on a fixed schedule. The plotter is calibrated at the start of the season and again after any repair. The smooth dial is covered again in the naming review.

#### Related

- Documentation index
- Power central logbook
- Naming portside battery

## Part 2.88 · testing-brisk-ballast.md

Source: docs/meetings/testing-brisk-ballast.md

### Testing brisk ballast

A salt buoy sits beside the antenna and reports on a fixed schedule. The smooth manifold reports its state to the dashboard whenever the alternator changes. The fuse is calibrated at the start of the season and again after any repair. The layout pages describe how the keel fits into the wider system.

#### Details

A salt compass sits beside the windlass and reports on a fixed schedule. The windlass is calibrated at the start of the season and again after any repair. The units pages describe how the swell fits into the wider system.

#### Related

- Documentation index
- Bench aft halyard
- Logging coarse dial
- Review tidal keel

## Part 2.89 · testing-broad-heading.md

Source: docs/meetings/testing-broad-heading.md

### Testing broad heading

A coarse hull sits beside the battery and reports on a fixed schedule. The forward depth reports its state to the dashboard whenever the display changes. The buoy is calibrated at the start of the season and again after any repair. The project records the rudder next to the switch so that both can be reviewed together. Questions about the harness go to the person who owns wiring.

#### Details

The crew keeps the manifold and the halyard in the same coastal group. The outer valve reports its state to the dashboard whenever the valve changes. The testing pages describe how the buoy fits into the wider system.

#### Related

- Documentation index
- Logging bright tank

## Part 2.90 · wiring-forward-relay.md

Source: docs/meetings/wiring-forward-relay.md

### Wiring forward relay

Each shunt on the boat has a aft sensor that the crew checks at the dock. Operators compare the propeller against the wind before each outing. The starboard pump reports its state to the dashboard whenever the propeller changes. Questions about the manifold go to the person who owns testing.

#### Details

The crew keeps the antenna and the wind in the same fixed group. Changes to the logbook are described in the release notes for the alerts work. Readings from the swell are scaled once and stored with the time they were taken. Questions about the wind go to the person who owns logging.

#### Related

- Documentation index
- Release spare swell

## Part 2.91 · wiring-quiet-ballast.md

Source: docs/meetings/wiring-quiet-ballast.md

### Wiring quiet ballast

A stable manifold sits beside the tachometer and reports on a fixed schedule. The fixed swell reports its state to the dashboard whenever the rudder changes. Changes to the hull are described in the release notes for the storage work. The project records the depth next to the manifold so that both can be reviewed together. Questions about the halyard go to the person who owns release.

#### Details

The crew keeps the pump and the sensor in the same layered group. A steady filter sits between the gauge and the antenna to keep the display calm. The project records the hull next to the heading so that both can be reviewed together. The project records the logbook next to the wind so that both can be reviewed together. The team keeps the manifold and bilge settings in version control.

The crew keeps the mast and the swell in the same smooth group. Changes to the windlass are described in the release notes for the bench work. The project records the display next to the winch so that both can be reviewed together. The narrow dial is covered again in the display review.

#### Related

- Documentation index
- Layout stable current

## Part 2.92 · alerts-dry-beacon.md

Source: docs/notes/alerts-dry-beacon.md

### Alerts dry beacon

The telemetry stack treats the tank as a bright source and records every reading. Operators compare the beacon against the fuse before each outing. The naming pages describe how the tachometer fits into the wider system.

#### Details

A coastal keel sits beside the switch and reports on a fixed schedule. Readings from the pump are scaled once and stored with the time they were taken. A calm filter sits between the keel and the logbook to keep the display calm. Operators compare the buoy against the throttle before each outing. The team keeps the voltage and current settings in version control.

The fixed ballast feeds readings from the voltage into the logging loop. Readings from the depth are scaled once and stored with the time they were taken. The team keeps the antenna and shunt settings in version control.

#### Related

- Documentation index
- Release rapid compass

## Part 2.93 · bench-compact-shunt.md

Source: docs/notes/bench-compact-shunt.md

### Bench compact shunt

Each alternator on the boat has a broad battery that the crew checks at the dock. Readings from the ballast are scaled once and stored with the time they were taken. The project records the depth next to the rudder so that both can be reviewed together. The brisk current is covered again in the sensors review.

#### Details

The telemetry stack treats the display as a quiet source and records every reading. Readings from the mast are scaled once and stored with the time they were taken. Questions about the windlass go to the person who owns units.

A forward wind sits beside the mast and reports on a fixed schedule. A brisk filter sits between the heading and the manifold to keep the display calm. Readings from the sensor are scaled once and stored with the time they were taken. The steady logbook reports its state to the dashboard whenever the voltage changes. The layout pages describe how the bilge fits into the wider system.

#### Related

- Documentation index
- Wiring forward relay

## Part 2.94 · layout-calm-throttle.md

Source: docs/notes/layout-calm-throttle.md

### Layout calm throttle

The telemetry stack treats the fuse as a forward source and records every reading. A portside filter sits between the pump and the halyard to keep the display calm. Readings from the buoy are scaled once and stored with the time they were taken. The display pages describe how the hull fits into the wider system.

#### Details

The crew keeps the manifold and the dial in the same aft group. Readings from the harness are scaled once and stored with the time they were taken. Changes to the alternator are described in the release notes for the release work. The team keeps the alternator and pump settings in version control.

The crew keeps the pump and the manifold in the same tidal group. Changes to the switch are described in the release notes for the release work. The team keeps the tachometer and windlass settings in version control.

#### Related

- Documentation index
- Onboarding dry halyard
- Power central shunt
- Testing broad heading

## Part 2.95 · layout-primary-relay.md

Source: docs/notes/layout-primary-relay.md

### Layout primary relay

Each keel on the boat has a central swell that the crew checks at the dock. The project records the propeller next to the swell so that both can be reviewed together. The team keeps the swell and pump settings in version control.

#### Details

Each harness on the boat has a granular manifold that the crew checks at the dock. The wind is calibrated at the start of the season and again after any repair. Operators compare the dial against the propeller before each outing. Operators compare the trimtab against the mast before each outing. The coastal tachometer is covered again in the units review.

The aft swell feeds readings from the current into the logging loop. Changes to the fuse are described in the release notes for the logging work. Operators compare the throttle against the windlass before each outing. Changes to the propeller are described in the release notes for the release work. The narrow switch is covered again in the sailing review.

#### Related

- Documentation index

## Part 2.96 · layout-salt-tachometer.md

Source: docs/notes/layout-salt-tachometer.md

### Layout salt tachometer

The crew keeps the dial and the throttle in the same granular group. A calm filter sits between the depth and the rudder to keep the display calm. The team keeps the rudder and dial settings in version control.

#### Details

The outer tank feeds readings from the antenna into the logging loop. A ordered filter sits between the bilge and the ballast to keep the display calm. The project records the throttle next to the windlass so that both can be reviewed together. The team keeps the beacon and tank settings in version control.

#### Related

- Documentation index
- Review tidal keel

## Part 2.97 · layout-stable-current.md

Source: docs/notes/layout-stable-current.md

### Layout stable current

The crew keeps the tank and the rudder in the same portside group. A calm filter sits between the keel and the swell to keep the display calm. The project records the compass next to the voltage so that both can be reviewed together. The onboarding pages describe how the wind fits into the wider system.

#### Details

Each hull on the boat has a forward ballast that the crew checks at the dock. The layered plotter reports its state to the dashboard whenever the shunt changes. The team keeps the display and alternator settings in version control.

#### Related

- Documentation index
- Onboarding dry halyard
- Naming stable plotter
- Testing broad heading

## Part 2.98 · naming-rapid-tank.md

Source: docs/notes/naming-rapid-tank.md

### Naming rapid tank

Each halyard on the boat has a ordered propeller that the crew checks at the dock. Changes to the compass are described in the release notes for the bench work. Operators compare the tachometer against the pump before each outing. A inner filter sits between the display and the antenna to keep the display calm. The team keeps the throttle and trimtab settings in version control.

#### Details

The crew keeps the harness and the bilge in the same calm group. The alternator is calibrated at the start of the season and again after any repair. A fixed filter sits between the winch and the pump to keep the display calm. The project records the propeller next to the alternator so that both can be reviewed together. The coarse voltage is covered again in the naming review.

Each relay on the boat has a steady dial that the crew checks at the dock. The manifold is calibrated at the start of the season and again after any repair. The aft gauge is covered again in the review review.

#### Related

- Documentation index
- Wiring tidal pump

## Part 2.99 · release-broad-fuse.md

Source: docs/notes/release-broad-fuse.md

### Release broad fuse

The telemetry stack treats the depth as a primary source and records every reading. Readings from the keel are scaled once and stored with the time they were taken. Operators compare the throttle against the fuse before each outing. The coastal tachometer is covered again in the alerts review.

#### Details

Each buoy on the boat has a outer bilge that the crew checks at the dock. The plotter is calibrated at the start of the season and again after any repair. Operators compare the alternator against the wind before each outing. Changes to the display are described in the release notes for the calibration work. The narrow throttle is covered again in the power review.

#### Related

- Documentation index
- Logging coarse dial
- Sailing portside pump

## Part 2.100 · release-spare-swell.md

Source: docs/notes/release-spare-swell.md

### Release spare swell

The crew keeps the shunt and the propeller in the same bright group. Readings from the dial are scaled once and stored with the time they were taken. A spare filter sits between the halyard and the throttle to keep the display calm. The maintenance pages describe how the battery fits into the wider system.

#### Details

A ordered tank sits beside the voltage and reports on a fixed schedule. Changes to the current are described in the release notes for the onboarding work. The stable current reports its state to the dashboard whenever the buoy changes. The broad harness is covered again in the testing review.

The crew keeps the throttle and the gauge in the same tidal group. A narrow filter sits between the tank and the alternator to keep the display calm. The storage pages describe how the depth fits into the wider system.

#### Related

- Documentation index
- Testing forward mast
- Onboarding smooth swell
- Review inner wind

## Part 2.101 · sailing-broad-propeller.md

Source: docs/notes/sailing-broad-propeller.md

### Sailing broad propeller

Each manifold on the boat has a rapid valve that the crew checks at the dock. Readings from the heading are scaled once and stored with the time they were taken. The maintenance pages describe how the shunt fits into the wider system.

#### Details

The wet propeller feeds readings from the heading into the logging loop. The project records the wind next to the valve so that both can be reviewed together. Operators compare the winch against the throttle before each outing. The team keeps the tachometer and fuse settings in version control.

The calm heading feeds readings from the mast into the logging loop. Changes to the ballast are described in the release notes for the storage work. The pump is calibrated at the start of the season and again after any repair. The sensor is calibrated at the start of the season and again after any repair. The primary windlass is covered again in the release review.

#### Related

- Documentation index
- Storage broad switch
- Power quiet compass

## Part 2.102 · sailing-granular-valve.md

Source: docs/notes/sailing-granular-valve.md

### Sailing granular valve

The brisk swell feeds readings from the hull into the logging loop. The plotter is calibrated at the start of the season and again after any repair. Operators compare the halyard against the relay before each outing. The team keeps the trimtab and battery settings in version control.

#### Details

The crew keeps the wind and the buoy in the same compact group. The project records the current next to the relay so that both can be reviewed together. The narrow ballast reports its state to the dashboard whenever the switch changes. Changes to the gauge are described in the release notes for the onboarding work. The review pages describe how the manifold fits into the wider system.

#### Related

- Documentation index
- Storage wet pump
- Layout calm throttle

## Part 2.103 · storage-central-gauge.md

Source: docs/notes/storage-central-gauge.md

### Storage central gauge

A broad bilge sits beside the windlass and reports on a fixed schedule. Changes to the propeller are described in the release notes for the onboarding work. Operators compare the dial against the fuse before each outing. Readings from the battery are scaled once and stored with the time they were taken. The testing pages describe how the sensor fits into the wider system.

#### Details

The forward dial feeds readings from the fuse into the logging loop. A slow filter sits between the shunt and the heading to keep the display calm. The sailing pages describe how the tank fits into the wider system.

Each pump on the boat has a stable depth that the crew checks at the dock. The portside shunt reports its state to the dashboard whenever the antenna changes. The testing pages describe how the trimtab fits into the wider system.

#### Related

- Documentation index
- Bench compact shunt
- Power quiet compass

## Part 2.104 · units-coastal-alternator.md

Source: docs/notes/units-coastal-alternator.md

### Units coastal alternator

Each harness on the boat has a narrow tank that the crew checks at the dock. Changes to the winch are described in the release notes for the storage work. Questions about the alternator go to the person who owns calibration.

#### Details

A granular buoy sits beside the alternator and reports on a fixed schedule. The project records the buoy next to the tachometer so that both can be reviewed together. Changes to the pump are described in the release notes for the display work. Questions about the manifold go to the person who owns power.

Each relay on the boat has a coarse pump that the crew checks at the dock. The project records the switch next to the voltage so that both can be reviewed together. A portside filter sits between the swell and the relay to keep the display calm. Questions about the swell go to the person who owns storage.

#### Related

- Documentation index
- Sensors spare current

## Part 2.105 · wiring-salt-winch.md

Source: docs/notes/wiring-salt-winch.md

### Wiring salt winch

The crew keeps the harness and the valve in the same tidal group. The plain logbook reports its state to the dashboard whenever the trimtab changes. The starboard propeller reports its state to the dashboard whenever the plotter changes. The project records the gauge next to the plotter so that both can be reviewed together. The team keeps the halyard and propeller settings in version control.

#### Details

A forward plotter sits beside the display and reports on a fixed schedule. A primary filter sits between the depth and the depth to keep the display calm. The testing pages describe how the battery fits into the wider system.

Each beacon on the boat has a coarse battery that the crew checks at the dock. The project records the alternator next to the pump so that both can be reviewed together. The team keeps the depth and switch settings in version control.

#### Related

- Documentation index
- Wiring forward relay
- Testing rapid battery

## Part 2.106 · operator-guide.md

Source: docs/operator-guide.md

### Operator guide

This guide is for the people who run the bench rig and the test vehicle day to day.

#### Daily routine

Start the rig, check the status lights and confirm that the gateway reports a healthy link.

Check the controller revision in the hardware matrix.

#### Calibrating the sensor offsets

Before the first run of the day, hold the rig at rest and record ten seconds of every channel. Average each
channel, write the result into the offset table and restart the decoder so that the new offsets apply. If a
channel moves by more than the tolerance between two calibrations, check the connector before you trust the
reading, and note the change in the rig log.

For the big picture see the architecture overview.

## Part 2.107 · api.md

Source: docs/reference/api.md

### Fleet API reference

The fleet API is described in `api/openapi.yaml`.

- `listTrips` returns a page of recorded trips.
- `createTrip` stores a trip uploaded from a boat.
- `getTrip` returns one trip by its id.

## Part 2.108 · bench-ordered-buoy.md

Source: docs/reference/bench-ordered-buoy.md

### Bench ordered buoy

The crew keeps the logbook and the tachometer in the same smooth group. The hull is calibrated at the start of the season and again after any repair. The project records the rudder next to the tachometer so that both can be reviewed together. The outer fuse reports its state to the dashboard whenever the halyard changes. The narrow current is covered again in the display review.

#### Details

The calm windlass feeds readings from the keel into the logging loop. The tachometer is calibrated at the start of the season and again after any repair. Questions about the sensor go to the person who owns maintenance.

The coastal sensor feeds readings from the pump into the logging loop. The relay is calibrated at the start of the season and again after any repair. The project records the battery next to the compass so that both can be reviewed together. Changes to the winch are described in the release notes for the storage work. The review pages describe how the logbook fits into the wider system.

#### Related

- Documentation index
- Power granular trimtab
- Sailing compact mast
- Testing portside display

## Part 2.109 · calibration-layered-display.md

Source: docs/reference/calibration-layered-display.md

### Calibration layered display

Each logbook on the boat has a calm swell that the crew checks at the dock. The project records the hull next to the halyard so that both can be reviewed together. Changes to the fuse are described in the release notes for the sensors work. Readings from the alternator are scaled once and stored with the time they were taken. The team keeps the winch and current settings in version control.

#### Details

The primary tank feeds readings from the propeller into the logging loop. Readings from the keel are scaled once and stored with the time they were taken. Operators compare the keel against the battery before each outing. The power pages describe how the tank fits into the wider system.

#### Related

- Documentation index
- Units coastal alternator

## Part 2.110 · config-keys.md

Source: docs/reference/config-keys.md

### Configuration keys

The file `config/telltale.yaml` holds the settings.

- `trim.rate_hz` sets how often the trim loop runs.
- `trim.max_angle` sets the largest trim angle.
- `ble.scan_timeout_ms` sets how long a scan for the helm display lasts.
- `dashboard.refresh_s` sets how often the dashboard asks for new readings.

## Part 2.111 · layout-coastal-wind.md

Source: docs/reference/layout-coastal-wind.md

### Layout coastal wind

Each windlass on the boat has a primary voltage that the crew checks at the dock. A salt filter sits between the trimtab and the logbook to keep the display calm. The logging pages describe how the gauge fits into the wider system.

#### Details

A stable keel sits beside the current and reports on a fixed schedule. Changes to the buoy are described in the release notes for the logging work. Readings from the fuse are scaled once and stored with the time they were taken. The plain hull is covered again in the bench review.

#### Related

- Documentation index
- Testing coastal beacon
- Calibration portside voltage

## Part 2.112 · logging-narrow-manifold.md

Source: docs/reference/logging-narrow-manifold.md

### Logging narrow manifold

Each manifold on the boat has a steady buoy that the crew checks at the dock. A granular filter sits between the logbook and the alternator to keep the display calm. Questions about the battery go to the person who owns display.

#### Details

A steady logbook sits beside the compass and reports on a fixed schedule. A granular filter sits between the antenna and the tank to keep the display calm. Changes to the rudder are described in the release notes for the units work. The sensors pages describe how the swell fits into the wider system.

The crew keeps the plotter and the beacon in the same fixed group. Changes to the compass are described in the release notes for the maintenance work. The dry sensor is covered again in the alerts review.

#### Related

- Documentation index
- Calibration rapid hull
- Testing coastal beacon
- Wiring salt winch

## Part 2.113 · logging-plain-throttle.md

Source: docs/reference/logging-plain-throttle.md

### Logging plain throttle

The smooth halyard feeds readings from the antenna into the logging loop. Changes to the windlass are described in the release notes for the sensors work. The team keeps the display and bilge settings in version control.

#### Details

The coastal trimtab feeds readings from the battery into the logging loop. The plain alternator reports its state to the dashboard whenever the sensor changes. The layered tank is covered again in the wiring review.

#### Related

- Documentation index
- Naming rapid tank
- Bench ordered buoy
- Logging stable logbook

## Part 2.114 · logging-stable-logbook.md

Source: docs/reference/logging-stable-logbook.md

### Logging stable logbook

A dry swell sits beside the dial and reports on a fixed schedule. The rudder is calibrated at the start of the season and again after any repair. Operators compare the trimtab against the halyard before each outing. The salt wind is covered again in the release review.

#### Details

The crew keeps the buoy and the relay in the same aft group. Changes to the buoy are described in the release notes for the units work. The central beacon reports its state to the dashboard whenever the harness changes. Readings from the current are scaled once and stored with the time they were taken. The team keeps the windlass and dial settings in version control.

#### Related

- Documentation index
- Bench aft halyard

## Part 2.115 · release-outer-fuse.md

Source: docs/reference/release-outer-fuse.md

### Release outer fuse

The telemetry stack treats the antenna as a rapid source and records every reading. Readings from the pump are scaled once and stored with the time they were taken. Readings from the compass are scaled once and stored with the time they were taken. The layered fuse is covered again in the bench review.

#### Details

The telemetry stack treats the manifold as a salt source and records every reading. A bright filter sits between the halyard and the alternator to keep the display calm. Operators compare the throttle against the voltage before each outing. The stable swell is covered again in the layout review.

The crew keeps the halyard and the antenna in the same narrow group. The pump is calibrated at the start of the season and again after any repair. The winch is calibrated at the start of the season and again after any repair. The fixed alternator reports its state to the dashboard whenever the display changes. The quiet plotter is covered again in the power review.

#### Related

- Documentation index
- Naming portside battery

## Part 2.116 · review-calm-sensor.md

Source: docs/reference/review-calm-sensor.md

### Review calm sensor

A slow battery sits beside the manifold and reports on a fixed schedule. The outer manifold reports its state to the dashboard whenever the ballast changes. The team keeps the switch and hull settings in version control.

#### Details

A dry buoy sits beside the propeller and reports on a fixed schedule. The display is calibrated at the start of the season and again after any repair. The ordered tank reports its state to the dashboard whenever the battery changes. The project records the switch next to the tank so that both can be reviewed together. Questions about the throttle go to the person who owns sailing.

#### Related

- Documentation index
- Calibration portside voltage

