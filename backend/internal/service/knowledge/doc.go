// Package knowledge serves the agent-facing Knowledge API (knowledge.getDocument, knowledge.decisionDocs and, in
// package knowledgesearch, knowledge.search; APP_DESIGN §12.2, §12.2.1) as transport-free handlers over the kit.
//
// Three things are shared with the search handler (m8a-04): Resolve picks the registered repository and worktree
// a call is about (§12.2 resolution order, step 1), Envelope builds the index info every result carries, and the
// trust helpers (Clean, Wrap, SafePath, EstimateTokens) treat repository text as untrusted data (§15.3 #16). The
// handlers never write: no index or ledger writes, no git commands.
package knowledge

import (
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Contributions are the constructors service.Register takes: knowledge.getDocument, knowledge.decisionDocs and the
// M8 read tools over existing engines (knowledge.findDecisions, checkPriorDecisions, impactOfChanges, docsForPaths,
// getAuthoritative, checkFreshness, getContext, beforeCreateDoc, getAgentInstructions, getHistory).
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodKnowledgeGetDocument, Handler: getDocumentOp}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodKnowledgeDecisionDocs,
				Handler: decisionDocsOp, Limits: kit.Limits{Default: 50, Max: 200},
			}
		},
		op(gen.MethodKnowledgeFindDecisions, findDecisionsOp),
		op(gen.MethodKnowledgeCheckPriorDecisions, checkPriorOp),
		op(gen.MethodKnowledgeImpactOfChanges, impactOfChangesOp),
		op(gen.MethodKnowledgeDocsForPaths, docsForPathsOp),
		op(gen.MethodKnowledgeGetAuthoritative, getAuthoritativeOp),
		op(gen.MethodKnowledgeCheckFreshness, checkFreshnessOp),
		op(gen.MethodKnowledgeGetContext, getContextOp),
		op(gen.MethodKnowledgeBeforeCreateDoc, beforeCreateDocOp),
		op(gen.MethodKnowledgeGetAgentInstructions, getAgentInstructionsOp),
		op(gen.MethodKnowledgeGetHistory, getHistoryOp),
	}
}

func op(method string, h kit.Handler) func() kit.Contribution {
	return func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
	}
}
