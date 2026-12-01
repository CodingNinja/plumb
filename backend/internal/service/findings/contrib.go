package findings

import (
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Contributions are the constructors service.Register takes: findings.list, findings.get, findings.setState,
// today.get, today.list and today.ack, the today and findings.settled topics, the finding and needs-you counts and the finding pins.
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
		op(gen.MethodFindingsList, listOp, kit.Limits{Default: 50, Max: 200}),
		op(gen.MethodFindingsGet, getOp, kit.Limits{}),
		op(gen.MethodFindingsSetState, setStateOp, kit.Limits{Default: 1, Max: 1}),
		op(gen.MethodTodayGet, todayGetOp, kit.Limits{}),
		op(gen.MethodTodayList, todayListOp, kit.Limits{Default: 50, Max: 200}),
		op(gen.MethodTodayAck, ackOp, kit.Limits{Default: 1, Max: 1}),
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicToday, Source: todayTopic}
		},
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicFindingsSettled, Source: settledTopic}
		},
		func() kit.Contribution { return &counter{Provider: provider(kit.KindSummaryCounter, "findings")} },
		func() kit.Contribution { return &pins{Provider: provider(kit.KindOverlayProvider, "finding-pins")} },
	}
}
