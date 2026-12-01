# m5-21: impact engine and query design

Context: impact (section 10.11) must stay pure and scale to huge graphs.

Decision:
- engines/impact takes a `Reverse(node)` lookup and a `Docs(id)` lookup, never a whole graph; query reads inbound edges lazily (at most 5 pages of 1000 per node) through GraphReader.Inbound.
- Heap ties: score, then node key (kind, id), then tier, then path length. Float floor has a 1e-9 epsilon so 0.25 x 0.6 keeps at 0.15.
- query runs the traversal twice: a probe pass to learn reached documents, then one paged scan of SnapshotDocuments and DocScores that stops when all are found, then the real pass with facts. Memory is bounded by the reached set.
- Simulate does not build the links oracle itself (the links pass owns it, indexer/links is not ours): the caller passes the linkres.Oracle and a LinkSource (M8 wiring from ContentReader.Links). The overlay removes the path (and for a rename adds the new one) and re-resolves only direct referrers of the seeds.
- A broken reference = resolved before (ok / ok_not_checked_out) and not after.

Why: no per-node SQL recursion (seam 56), no full-history work, nothing quadratic.

Revisit if: a point lookup for document facts (path, intent, authority) is added to the stores; then drop the scan.
