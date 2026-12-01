package claims

import (
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// Contributions are the constructors service.Register takes: claims.get, documents.implementation and
// documents.overlays, the claim pins, the claim and implementation tab counts and the systems, decisions and ideas
// counts of the sidebar.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler, lim kit.Limits) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: lim}
		}
	}
	provider := func(kind, id string) kit.Provider {
		return kit.Provider{Pack: kit.CorePack, Version: version, Kind: kind, ID: id}
	}
	return []func() kit.Contribution{
		op(gen.MethodClaimsGet, getOp, kit.Limits{}),
		op(gen.MethodDocumentsImplementation, implementationOp, kit.Limits{Default: implementationDefault, Max: implementationMax}),
		op(gen.MethodDocumentsOverlays, overlaysOp, kit.Limits{Default: overlaysDefault, Max: overlaysMax}),
		func() kit.Contribution { return &pins{Provider: provider(kit.KindOverlayProvider, "claim-pins")} },
		func() kit.Contribution { return tabCounts{provider(kit.KindDetailEnricher, "claim-tabs")} },
		func() kit.Contribution {
			return systemsCounter{provider(kit.KindSummaryCounter, "systems-decisions-ideas")}
		},
	}
}
