### m2-go-08-tree-size-unknown · 2026-11-25 · M2-go · TreeLister reports unknown size as -1
Context: m2-06 dropped `-l` in partial clones (it lazily fetches blobs even with GIT_NO_LAZY_FETCH=1 on 2.40.1). `repo.TreeEntry.Size` is int64 and documents -1 for a gitlink; Swift used nil.
Decision: `NewTreeLister(target, partialClone)` omits `-l` when partialClone is true; entries then carry Size -1, like gitlinks. `Reader.Info` gives the size of a present blob.
Revisit if: `Size` becomes a pointer or gets a separate "known" flag in core/repo.
