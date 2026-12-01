# m3b-05: burst replace is scoped to the repo; lineage edges leave with their document

Context: `revisions` has no repo_id column, so `ReplaceBursts` could touch other repositories' rows in a shared index DB.

Decision: `ReplaceBursts` clears `revisions.burst_id` only for bursts of this repo (`burst_id IN (SELECT id FROM doc_bursts WHERE repo_id = ?)`) and emits deletes only for this repo's burst keys. `deleteDocument` also deletes the document's DERIVED_FROM / RENAMED_FROM rows (rule lineage@1, src or dst), so no edge points at a vanished uid. A two-repo contract case is not added: the fixture builds one repo; the scoping is in the SQL. The lineage case in the contract suite checks the edge removal.

Revisit if: the contract fixture gains a second repository.
