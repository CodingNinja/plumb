package lists

import (
	"context"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func directivesOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DirectivesListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	dr, err := directiveReader(r)
	if err != nil {
		return nil, err
	}
	recs, next, err := dr.Directives(ctx, snap.Key, store.DirectiveFilter{Agent: p.Agent}, page)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	rows := make([]gen.DirectiveRow, len(recs))
	for i := range recs {
		rows[i] = directiveRow(&recs[i], docPath(ctx, r, recs[i].Doc.String(), paths))
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.DirectivesListResult{Directives: rows, NextCursor: call.Next(next), Meta: meta}, nil
}

func directiveRow(d *store.DirectiveRecord, path string) gen.DirectiveRow {
	return gen.DirectiveRow{
		Key: d.Key, DocUID: d.Doc.String(), SourcePath: path, Line: int64(d.Line), Text: d.Text, Modality: d.Modality,
		Subject: d.Subject, ScopeGlob: d.ScopeGlob, Agents: append([]string{}, d.Agents...), IsAbsolute: d.IsAbsolute,
		Origin: d.Origin, RuleID: d.RuleID,
	}
}

func stacksOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.StacksListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	dr, err := directiveReader(r)
	if err != nil {
		return nil, err
	}
	recs, next, err := dr.Stacks(ctx, snap.Key, p.Agent, "", page)
	if err != nil {
		return nil, err
	}
	rows := make([]gen.StackRow, len(recs))
	for i := range recs {
		rows[i] = stackRow(&recs[i])
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.StacksListResult{Stacks: rows, NextCursor: call.Next(next), Meta: meta}, nil
}

func stackRow(s *store.StackRecord) gen.StackRow {
	entries := make([]gen.StackEntry, len(s.Entries))
	for i := range s.Entries {
		e := &s.Entries[i]
		entries[i] = gen.StackEntry{
			DocUID: e.Doc.String(), Path: e.Path, TokensEst: int64(e.TokensEst),
			Imports: append([]string{}, e.Imports...), BrokenImports: append([]string{}, e.BrokenImports...),
		}
	}
	return gen.StackRow{Agent: s.Agent, Directory: s.Directory, TokensEst: int64(s.TokensEst), Entries: entries}
}
