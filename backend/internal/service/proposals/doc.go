// Package proposals is the documentation contract and review queue of APP_DESIGN 12.2.2 and 12.6: the agent write
// tools (propose_change, register_decision, supersede, report_session) queue ledger.proposals rows and answer with
// prior matches, refuted matches and authority warnings at once; a person then lists, applies, accepts, rejects
// with a reason or defers them (proposals.*). Agents may propose; only a person changes truth.
package proposals

import (
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler, lim kit.Limits) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: lim}
		}
	}
	one := kit.Limits{Default: 1, Max: 1}
	return []func() kit.Contribution{
		topicContribution,
		op(gen.MethodKnowledgeProposeChange, proposeChangeOp, one),
		op(gen.MethodKnowledgeRegisterDecision, registerDecisionOp, one),
		op(gen.MethodKnowledgeSupersede, supersedeOp, one),
		op(gen.MethodKnowledgeReportSession, reportSessionOp, one),
		op(gen.MethodProposalsList, listOp, kit.Limits{Default: 50, Max: 100}),
		op(gen.MethodProposalsGet, getOp, one),
		op(gen.MethodProposalsAccept, acceptOp, one),
		op(gen.MethodProposalsReject, rejectOp, one),
		op(gen.MethodProposalsDefer, deferOp, one),
		op(gen.MethodProposalsApply, applyOp, one),
		op(gen.MethodProposalsUndo, undoOp, one),
	}
}

// fileLocks serialise applies to one file, so two applies cannot both pass the fit check and write.
var fileLocks sync.Map // path -> *sync.Mutex

func lockFile(path string) (unlock func()) {
	m, _ := fileLocks.LoadOrStore(path, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
