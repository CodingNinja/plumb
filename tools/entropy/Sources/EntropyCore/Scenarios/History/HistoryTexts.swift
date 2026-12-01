import Foundation

/// Document texts for the branch scenarios. Branch tips are needed again for the worktree edits and the ledger
/// anchors, so they live here as constants.
enum CanDecoderTexts {
    static let timeoutsMain = """
    # CAN decoder timeouts

    The CAN decoder assembles multi-frame messages from the bus and hands complete messages to the trim governor.

    ## Frame assembly

    Frame assembly: timeout 100 ms per frame. A partial frame is dropped when the timeout expires, and the drop is
    counted in the bus health statistics.

    ## Retries

    A dropped frame is never requested again. The sender repeats every message at 10 Hz, so the next copy arrives
    within one period.

    """

    static let timeoutsBranch = """
    # CAN decoder timeouts

    The CAN decoder assembles multi-frame messages from the bus and hands complete messages to the trim governor.

    ## Frame assembly

    Frame assembly: timeout 50 ms per frame. A partial frame is dropped when the timeout expires, and the drop is
    counted in the bus health statistics.

    ## Retries

    A dropped frame is never requested again. The sender repeats every message at 10 Hz, so the next copy arrives
    within one period.

    """

    static let frameLayout = """
    # CAN frame layout

    Every telemetry message starts with an eleven bit identifier, followed by up to eight data bytes.

    ## Fields

    - Byte 0 holds the message counter, which wraps at 255.
    - Bytes 1 and 2 hold the sensor value, big endian, in tenths of the unit.
    - Byte 3 holds the status flags: bit 0 is stale, bit 1 is out of range.

    """

    static let frameLayoutEdited = frameLayout + """

    ## Open questions

    Whether byte 4 carries the sensor temperature on the new gauge revision is still unconfirmed.

    """

    static let errorHandling = """
    # CAN decoder error handling

    The decoder counts every error class separately and never throws on a bad frame.

    ## Error classes

    - A checksum mismatch discards the frame and increments the checksum counter.
    - A counter gap larger than three raises the gap alarm for the channel.
    - A frame for an unknown identifier is logged once and then ignored.

    """

    static let errorHandlingEdited = errorHandling + """

    ## Bench behaviour

    On the bench rig the gap alarm fires after a cold start, because the first message has no predecessor.

    """

    static let bringUpNotes = """
    # CAN bring-up notes

    Notes from the bench session with the new gauge revision.

    Frame assembly: timeout 25 ms while the bench rig is attached, to make dropped frames easy to provoke.

    """
}

enum CiNotesTexts {
    static let first = """
    # CI notes

    Every push builds the Swift package and runs the unit tests on a macOS runner.

    ## Caches

    The Swift build cache is keyed by the lockfile and is dropped weekly.

    """

    static let second = first + """

    ## Nightly bench job

    A nightly job replays the recorded trips from the bench against the current build and posts the summary to the
    team channel.

    """
}

enum LedgerTexts {
    static let first = """
    # Ledger design

    The ledger keeps what a person decided about a document, apart from the index that can be rebuilt at any time.

    ## Goals

    - Judgments survive a rebuild of the index.
    - Judgments never leave the machine.

    """

    static let second = first + """

    ## Keys

    A judgment is keyed to the document it was made about. The document id comes from the commit that first added
    the file on the default branch, so a document that exists only on a branch gets an id from the branch instead.
    Every judgment also stores an anchor: the path, the content id and a short signature of the text as it looked
    when the judgment was made.

    """

    static let third = second + """

    ## Migration

    The ledger schema is versioned. A migration runs inside one transaction, writes a backup first and refuses to
    start when the backup cannot be written.

    """
}

enum TrimNotesTexts {
    static let first = """
    # Trim tuning notes

    Working notes on tuning the trim governor against the recorded sea trials.

    ## Starting point

    The governor starts from the factory gains and moves one gain at a time, so every trial result can be traced to
    one change.

    """

    static let second = first + """

    ## First sea trial

    With the factory gains the boat porpoised above 28 knots. Halving the integral gain removed the oscillation and
    cost about half a second of settling time after a throttle step.

    """
}

enum FieldTestTexts {
    static let log = """
    # Field test log

    A running list of what the crew found on the water, newest last.

    ## Entries

    - The depth reading drops out for a few seconds when the bilge pump starts.
    - The helm display stays readable in direct sunlight at the middle brightness setting.
    - The phone link reconnects on its own after the boat leaves and re-enters range.

    """
}

enum RetentionTexts {
    static let policy = """
    # Data retention policy

    How long Telltale keeps what it records, and who may delete it.

    ## Trips

    Recorded trips are kept for one year on the device and are deleted oldest first when storage runs low.

    ## Diagnostics

    Diagnostic bundles are kept for 30 days and are never uploaded without the owner confirming each upload.

    """
}
