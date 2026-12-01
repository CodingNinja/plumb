# Trim controller sources

This folder holds the trim controller sources. The notes below describe its timing, limits and entry points.

## Timing

- The trim loop runs at 10 Hz (`kRateHz`).
- The watchdog trips after 250 ms without a sensor reading (`kWatchdogMs`).
- The controller waits 5 ticks before it commands the actuator (`kWarmupTicks`).
- The controller counts as settled after 400 ms (`kSettleMs`).
- The controller waits 1500 ms after boot before it starts (`kBootDelayMs`).
- Failed sensor reads are retried up to 3 times (`maxRetries`).
- The older fallback path lives in `trim_legacy.cpp`.

## Limits

- The largest trim angle is 12 degrees (`kMaxAngleDeg`).
- The actuator moves 1 degree per step (`kStepDeg`).
- Changes smaller than 2 degrees are ignored (`kDeadbandDeg`).
- The controller keeps the last 32 samples (`kHistoryLen`).
- The trim pump is limited to 80 percent (`kPumpLimitPct`).
- The sample buffer holds 64 entries (`kSampleBufferSize`).
- The angle changes by at most 3 degrees per second (`kSlewLimitDegPerS`).
- `clampAngle()` limits an angle to the allowed range.
- `applyDeadband()` zeroes changes inside the deadband.

## Entry points

- `computeTrim()` returns the next angle toward the target.
- `smoothSamples()` averages recent sensor samples.
- `readTrimSensor()` reads the raw trim sensor.
- `commandActuator()` sends an angle to the motor.
- `resetController()` clears the controller state.
- `isSettled()` reports whether the angle has settled.
- `currentAngle()` returns the last measured angle.
