#include "trim_control.h"
#include "trim_limits.h"
#include "trim_rate.h"

namespace trim {

namespace {

int stepToward(int from, int to) {
    if (to > from) return from + kStepDeg;
    if (to < from) return from - kStepDeg;
    return from;
}

int g_angle = 0;

}  // namespace

int computeTrim(int targetDeg, int currentDeg) { return clampAngle(stepToward(currentDeg, targetDeg)); }
int smoothSamples(const int* samples, int count) {
    int total = 0;
    for (int i = 0; i < count; ++i) total += samples[i];
    return count > 0 ? total / count : 0;
}
int readTrimSensor() { return g_angle; }
void commandActuator(int degrees) { g_angle = clampAngle(degrees); }
void resetController() { g_angle = 0; }
bool isSettled() { return applyDeadband(g_angle) == 0; }
int currentAngle() { return g_angle; }
TrimMode selectMode(int speedKnots) { return speedKnots > 5 ? TrimMode::Auto : TrimMode::Manual; }
void exportTrimLog(const char* path) { (void)path; }
int clampAngle(int degrees) { return degrees > kMaxAngleDeg ? kMaxAngleDeg : degrees; }
int applyDeadband(int degrees) { return degrees < kDeadbandDeg && degrees > -kDeadbandDeg ? 0 : degrees; }

}  // namespace trim
