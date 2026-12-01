// Package scores is the engine adapter of the document service (mp-14): it lights up what M4's engines stored.
//
// A kit.DetailEnricher and a kit.RowEnricher fill freshness, validity, authority, intent and lifecycle in
// documents.get and documents.list from the score store (store.ScoreReader) and nothing else: a value the stored rows
// do not hold stays in its "unknown" form. documents.verification and the human-only documents.verify read and write
// the lockfile of a verification through the ledger's JudgmentStore, with the proposed dependencies taken from the
// document's relationships in the graph (store.GraphReader). The "verified" kit.DiffBaseProvider serves the content
// the document had when it was last verified, and the "core/graph" kit.ConnectionProvider serves the graph's edges.
//
// The score and graph stores are reached with kit.As on the repository, never through a concrete type (S56), and every
// edge type and node kind passes as a string.
package scores

import (
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// version is the version the contributions of this package carry.
const version = "1"

// Contributions are the constructors service.Register takes: documents.verification and documents.verify, the detail
// and row enrichers, the "verified" diff base and the "core/graph" connection provider. The enrichers share one cache
// of the score tables.
func Contributions() []func() kit.Contribution {
	c := &cache{}
	op := func(method string, h kit.Handler, l kit.Limits) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: l}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodDocumentsVerification, verificationOp, kit.Limits{Default: 1, Max: 1}),
		op(gen.MethodDocumentsVerify, verifyOp, kit.Limits{Default: 1, Max: 1}),
		func() kit.Contribution { return newDetailEnricher(c) },
		func() kit.Contribution { return newRowEnricher(c) },
		func() kit.Contribution { return newVerifiedBase() },
		func() kit.Contribution { return newGraphConnections() },
	}
}
