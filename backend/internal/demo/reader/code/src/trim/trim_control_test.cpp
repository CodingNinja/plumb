#include "trim_control.h"

TEST_CASE("computeTrim moves one step toward the target") {
    REQUIRE(trim::computeTrim(5, 0) == 1);
}
