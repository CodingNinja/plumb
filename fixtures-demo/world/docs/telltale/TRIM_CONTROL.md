# Trim control reference

This page lists the modules that make up the trim control loop. See [TRIM.md](TRIM.md) for the overview.

- `Sources/EngineTrim/TrimGovernor.swift` coordinates the loop.
- `Sources/EngineTrim/TrimLimits.swift` holds the angle limits.
- `Sources/EngineTrim/TrimFilter.swift` smooths the sensor input.
- `Sources/EngineTrim/TrimActuator.swift` drives the motor.
- `Sources/EngineTrim/TrimCalibration.swift` stores the zero position.
