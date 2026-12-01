#pragma once

namespace trim {

// Loop timing for the trim controller.
constexpr int kRateHz = 20;
constexpr int kWatchdogMs = 300;
constexpr int kWarmupTicks = 5;
constexpr int kSettleMs = 400;
constexpr int kBootDelayMs = 1500;
constexpr int kLogIntervalMs = 2000;

}  // namespace trim
