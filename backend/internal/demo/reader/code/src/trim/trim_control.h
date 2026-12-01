#pragma once

namespace trim {

enum class TrimMode { Manual, Auto, Hold };

struct TrimStatus {
    int angleDeg;
    TrimMode mode;
    bool settled;
};

int computeTrim(int targetDeg, int currentDeg);
int smoothSamples(const int* samples, int count);
int readTrimSensor();
void commandActuator(int degrees);
void resetController();
bool isSettled();
int currentAngle();
TrimMode selectMode(int speedKnots);
void exportTrimLog(const char* path);

}  // namespace trim
