# m4-06: the L1 dirty set (one-hop neighbours)

Context: §10 says engines run "incrementally over a dirty set (docs/files touched by the last batch plus one-hop neighbours)" and the card names links_target and relationships as the hops, without fixing the exact rule. The pipeline (m4-13) passes the batch's docs and files as Input.Batch with Mode Dirty.

Decision (runner_dirty.go, computed once per run, before the first L1 engine):
- Seeds: the batch docs and files, plus each batch doc's snapshot path and the snapshot doc at each batch file.
- Out through links: TargetDoc and TargetFile of every link resolution of a seed doc's content (resolutions are S5 output, so already current for the batch).
- In through links: docs whose content has a resolution targeting a seed file (LinkResolutionReader.InboundSources). That is the resolved form of the links_target index: LinksTargeting matches targets as written, which misses relative links, and InboundSources also names links whose target went missing.
- Either way through relationships: the doc and file ends of every stored edge, any rule and layer, leaving or entering a seed doc or file node. These edges are the previous run's, so a link that the batch removed still dirties its old target. Other node kinds are ignored (they are not L1 dirty units).
- A doc found adds its snapshot path and a file found the snapshot doc at it: same node, not a second hop. Neighbours of neighbours are not added.
- L2 always runs over the whole snapshot (Env.Dirty nil), as the card says; Mode applies only to L1.

Why: one pass of reads (one SnapshotDocuments listing plus a few indexed reads per seed), deterministic (sorted), and covers added, removed and retargeted links.

Revisit if: an engine needs two-hop invalidation (for example duplicate clusters), or the snapshot listing becomes too large for a storm batch (then look up paths per doc instead).
