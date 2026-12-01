#pragma once

namespace trim {

// Angle limits in degrees.
constexpr int kMaxAngleDeg = 15;
constexpr int kStepDeg = 1;
constexpr int kDeadbandDeg = 2;
constexpr int kHistoryLen = 32;
constexpr int kPumpLimitPct = 80;
constexpr int kSampleBufferSize = 64;
constexpr int kSlewLimitDegPerS = 3;

int clampAngle(int degrees);
int applyDeadband(int degrees);

}  // namespace trim
