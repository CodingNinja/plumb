### m2-01-session-records · 2026-11-13 · M2 · GitSession.records yields raw stdout chunks
Context: The brief gives GitSession `send(Data)`, `records`, `close`. A `cat-file --batch-command` reply is a header line plus a body of a stated size, so no single separator frames it.
Decision: `GitSession.records` is an `AsyncThrowingStream<Data, Error>` of stdout chunks in arrival order; the consumer (m2-06 ObjectReader) frames them. One-shot `GitRunning.records(_:in:separator:)` does split on a separator (NUL by default).
Why: Separator framing would corrupt blob bodies that contain the separator.
Revisit if: m2-02/m2-06 want a framing helper; add it on top of the chunk stream, not in the protocol.
