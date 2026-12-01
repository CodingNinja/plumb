// Package lists serves the plain list ops of the knowledge rows that had a count but no list: systems.list,
// decisions.list, ideas.list, directives.list and stacks.list (batch 2 item 11, decisions/b2-11-basic-list-ops.md). Each op reads one page of the
// M5 store through the reader on the repository's index handle (SubsystemReader, DecisionReader) and maps it to
// wire rows; nothing is derived here. The designed screens (APP_DESIGN 4.5.4 to 4.5.7, b2-07) use the same list ops
// plus systems.get and decisions.get (decisions/b2-07-knowledge-screens.md).
package lists

import (
	"errors"
	"fmt"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

var errNoStores = errors.New("lists: the runtime does not serve the knowledge stores")

// Contributions are the constructors service.Register takes: the knowledge list and detail ops.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: kit.Limits{Default: 50, Max: 200}}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodSystemsList, systemsOp),
		op(gen.MethodDecisionsList, decisionsOp),
		op(gen.MethodIdeasList, ideasOp),
		op(gen.MethodSystemsGet, systemsGetOp),
		op(gen.MethodSystemsGraph, systemsGraphOp),
		op(gen.MethodDecisionsGet, decisionsGetOp),
		op(gen.MethodDirectivesList, directivesOp),
		op(gen.MethodStacksList, stacksOp),
	}
}

func subsystemReader(r kit.Repo) (store.SubsystemReader, error) {
	s, ok := kit.As[store.SubsystemReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no SubsystemReader on the index of %s", errNoStores, r.ID())
	}
	return s, nil
}

func decisionReader(r kit.Repo) (store.DecisionReader, error) {
	d, ok := kit.As[store.DecisionReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no DecisionReader on the index of %s", errNoStores, r.ID())
	}
	return d, nil
}

func directiveReader(r kit.Repo) (store.DirectiveReader, error) {
	d, ok := kit.As[store.DirectiveReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no DirectiveReader on the index of %s", errNoStores, r.ID())
	}
	return d, nil
}
