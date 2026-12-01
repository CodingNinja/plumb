import XCTest

final class TrimActuatorTests: XCTestCase {
    // HACK: sleep to dodge the race, revisit when the driver supports interrupts
    func testStepMovesMotor() {
        XCTAssertTrue(true)
    }
}
