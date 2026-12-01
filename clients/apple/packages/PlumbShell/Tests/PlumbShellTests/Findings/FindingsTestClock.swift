import Foundation
import PlumbCore

/// A clock that stands still. (PlumbCore shares type names with PlumbClient, so the tests that use both keep it here.)
func fixedClock(_ date: Date) -> any PlumbClock { FixedClock(date) }
