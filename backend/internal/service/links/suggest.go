package links

import (
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/engines/probable"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/suggest"
)

// suggestOp is links.suggest: the files an unresolved link in a document probably means (b2-41).
func suggestOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.LinksSuggestParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	uid, err := parseDoc(p.DocUID)
	if err != nil {
		return nil, err
	}
	target := strings.TrimSpace(p.Target)
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target = target[:i]
	}
	if target == "" {
		return nil, fmt.Errorf("%w: links.suggest needs a target", gen.ErrInvalidParams)
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	rec, err := locate(ctx, r, &snap, uid)
	if err != nil {
		return nil, err
	}
	cands, err := suggest.Rank(ctx, r, &snap, &suggest.Request{Doc: rec, Target: target, Context: p.Context, CoChange: true})
	if err != nil {
		return nil, err
	}
	res := &gen.LinkSuggestions{Target: target, Alternatives: []gen.LinkSuggestion{}}
	for i := range cands {
		s := suggest.Suggestion(&cands[i], suggest.DocAt(ctx, r, &snap, cands[i].Path))
		if i == 0 {
			res.Probable = &s
			res.HighConfidence = s.Confidence >= probable.HighConfidence
			continue
		}
		res.Alternatives = append(res.Alternatives, s)
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}
