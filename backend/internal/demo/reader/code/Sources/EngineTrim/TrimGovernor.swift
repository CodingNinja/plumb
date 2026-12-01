import Foundation

/// Generated sample code for the telltale fixture: TrimGovernor.
public struct TrimGovernor {
    public var mastGain: Int

    public init(mastGain: Int = 4) {
        self.mastGain = mastGain
    }

    public func gatherSwitch(_ value: Int) -> Int {
        (value &* 10 &+ 30) / mastGain
    }

    public func balanceBilge(_ value: Int) -> Int {
        (value &* 7 &+ 32) / mastGain
    }

    public func adjust1(_ value: Int) -> Int {
        clamp(value) + 1
    }

    public func adjust2(_ value: Int) -> Int {
        clamp(value) + 2
    }
}
