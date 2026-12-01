// Package agents serves agents.sessions (ag-03): the agent sessions the Claude Code hooks reported, as receipts. The
// runtime does the work (it reads the hook spool and the stores); this package is the op, so a runtime that keeps no
// sessions (a test fake) answers with an empty list.
package agents

import (
	"context"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodAgentsSessions, Handler: sessionsOp,
				Limits: kit.Limits{Default: 20, Max: 100},
			}
		},
	}
}

// sessionSource is what a runtime offers when it keeps hooked sessions (the daemon does).
type sessionSource interface {
	AgentSessions(ctx context.Context, p *gen.AgentsSessionsParams) (*gen.AgentsSessionsResult, error)
}

func sessionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AgentsSessionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if src, ok := kit.As[sessionSource](call.Runtime); ok {
		return src.AgentSessions(ctx, &p)
	}
	now := call.Runtime.Clock().Now().UTC().Truncate(time.Second)
	return &gen.AgentsSessionsResult{
		Sessions: []gen.AgentSessionReceipt{},
		Meta:     gen.ResultMeta{SnapshotID: "sessions@none", IndexedAt: now},
	}, nil
}
