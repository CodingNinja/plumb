### m2-06-ls-tree-size-in-partial-clones · 2026-11-13 · M2 · TreeLister drops `-l` in partial clones
Context: the spec lists `ls-tree -r -z --full-tree -l <commit>`. On git 2.40.1 in a `blob:none` clone, `-l` reads every blob's size, which lazily fetches each missing blob, even with `GIT_NO_LAZY_FETCH=1` (seen against the partialClone fixture: "could not fetch <oid> from promisor remote"). That breaks never-fetch (P5, §15.3 #11).
Decision: `TreeLister(runner:isPartialClone:)` adds `-l` only when `isPartialClone` is false. In partial clones entries have `size = nil`; callers wanting a size for a present blob ask `ObjectReader.info` (presence-gated).
Why: Without sizes the listing reads trees only, which are always local.
Revisit if: V31 shows a git version where `-l` is safe in partial clones, or a consumer needs sizes for whole trees.
