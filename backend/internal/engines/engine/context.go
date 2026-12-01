package engine

// L1Context is what every engine may depend on in the L1 pass (§10.0 L1Input): the snapshot being derived and the
// versions of the rules, engines and adapters in force. It deliberately has no time, clock or ledger field: L1
// output is a function of the repository, git and these versions only, and is cacheable per content OID and
// snapshot.
type L1Context struct {
	// SnapshotView names the snapshot being derived (store.SnapshotKey.ViewID: "primary", "branch:<ref>",
	// "worktree:<path>" or "commit:<oid>").
	SnapshotView string
	// RuleVersions maps each rule, engine and adapter name to its version. Readers look names up; they never
	// range over the map into output without sorting.
	RuleVersions map[string]int
}

// L2Context is what an L2 engine may depend on (§10.0 L2Input): the L1 context plus the frozen as_of and the hash of
// the ledger snapshot. The same (repository, git, versions, LedgerHash, AsOf) gives byte-identical L1 + L2.
type L2Context struct {
	L1 L1Context
	// AsOf is the injected clock's most recent day-boundary tick, Unix ms UTC (meta.as_of). Every timestamp an L2
	// engine writes equals it.
	AsOf int64
	// LedgerHash is the sha256 of the ledger snapshot's canonical encoding (meta.ledger_hash).
	LedgerHash string
}
