package lists

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/rules"
	"plumb.app/backend/internal/store"
)

// systemsGetOp: one system with its documents, decisions and ideas. Documents are the system's members of kind doc,
// decisions and ideas are those the extractors filed under the system's key.
func systemsGetOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SystemsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return nil, err
	}
	rec, err := findSystem(ctx, sr, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	out := &gen.SystemsGetResult{System: systemRow(&rec), Documents: []gen.SystemDocument{}, Decisions: []gen.KnowledgeRef{}, Ideas: []gen.KnowledgeRef{}}
	if rec.ParentKey != "" {
		parent, err := systemTitles(ctx, r, snap.Key, map[string]bool{rec.ParentKey: true})
		if err != nil {
			return nil, err
		}
		out.ParentTitle = parent[rec.ParentKey]
	}
	if err := fillDocuments(ctx, r, sr, snap.Key, &rec, out); err != nil {
		return nil, err
	}
	dr, err := decisionReader(r)
	if err != nil {
		return nil, err
	}
	decisions, moreDecisions, err := dr.Visible(ctx, snap.Key, store.DecisionFilter{Subsystem: rec.Key}, store.Page{Limit: knowledgeCap})
	if err != nil {
		return nil, err
	}
	for i := range decisions {
		out.Decisions = append(out.Decisions, knowledgeRef(decisions[i].Key, decisions[i].Title, string(decisions[i].Status)))
	}
	ideas, moreIdeas, err := dr.Ideas(ctx, snap.Key, store.IdeaFilter{Subsystem: rec.Key}, store.Page{Limit: knowledgeCap})
	if err != nil {
		return nil, err
	}
	askers := map[string]docFacts{}
	for i := range ideas {
		ref := knowledgeRef(ideas[i].Key, ideas[i].Title, string(ideas[i].Status))
		if ideas[i].Status == store.IdeaOpenQuestion && ideas[i].SourceDocID != "" {
			doc := docOf(ctx, r, ideas[i].SourceDocID, askers)
			ref.AskedByDocUID, ref.AskedByPath, ref.RaisedAt = ideas[i].SourceDocID, doc.path, doc.created
		}
		out.Ideas = append(out.Ideas, ref)
	}
	out.KnowledgeTruncated = moreDecisions != "" || moreIdeas != ""
	if t := snapshotTable(ctx, call, r, &snap); t != nil {
		if err := t.fillPage(ctx, sr, &snap, &rec, out, rules.ChecksOff(ctx, call.Runtime)); err != nil {
			return nil, err
		}
	}
	if out.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return out, nil
}

// findSystem reads the snapshot's systems in key order up to key; the store has no read by key.
func findSystem(ctx context.Context, sr store.SubsystemReader, snap store.SnapshotKey, key string) (store.SubsystemRecord, error) {
	page := store.Page{Limit: lookupPage}
	for {
		recs, next, err := sr.Subsystems(ctx, snap, page)
		if err != nil {
			return store.SubsystemRecord{}, err
		}
		for i := range recs {
			switch {
			case recs[i].Key == key:
				return recs[i], nil
			case recs[i].Key > key:
				return store.SubsystemRecord{}, fmt.Errorf("%w: system %q", store.ErrNotFound, key)
			}
		}
		if next == "" {
			return store.SubsystemRecord{}, fmt.Errorf("%w: system %q", store.ErrNotFound, key)
		}
		page.Cursor = next
	}
}

// fillDocuments lists the system's document members: direct ones first, then by weight, then by path, at most
// memberLimit of the first memberScan members the store returns (it orders them by id, not by closeness).
func fillDocuments(ctx context.Context, r kit.Repo, sr store.SubsystemReader, snap store.SnapshotKey, rec *store.SubsystemRecord, out *gen.SystemsGetResult) error {
	owner := store.OwnerRef{Kind: store.OwnerSubsystem, Key: rec.Key}
	var docs []store.MemberRecord
	page := store.Page{Limit: lookupPage}
	more := false
	for range memberScan / lookupPage {
		members, next, err := sr.Members(ctx, snap, owner, page)
		if err != nil {
			return err
		}
		for i := range members {
			if _, err := core.ParseDocUID(members[i].MemberID); err == nil && members[i].MemberKind == store.MemberDoc {
				docs = append(docs, members[i])
			}
		}
		if more = next != ""; !more {
			break
		}
		page.Cursor = next
	}
	out.DocumentsTruncated = more
	paths := map[string]string{}
	rows := make([]gen.SystemDocument, len(docs))
	for i := range docs {
		m := &docs[i]
		rows[i] = gen.SystemDocument{DocUID: m.MemberID, Path: docPath(ctx, r, m.MemberID, paths), Tier: m.Tier, Reason: m.Reason}
	}
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		return cmp.Or(cmp.Compare(tierRank(docs[a].Tier), tierRank(docs[b].Tier)), -cmp.Compare(docs[a].Weight, docs[b].Weight),
			cmp.Compare(rows[a].Path, rows[b].Path))
	})
	for _, i := range idx {
		if len(out.Documents) == memberLimit {
			out.DocumentsTruncated = true
			break
		}
		out.Documents = append(out.Documents, rows[i])
	}
	return nil
}

// tierRank orders the member tiers: direct before structural before anything else.
func tierRank(tier string) int {
	switch tier {
	case "direct":
		return 0
	case "structural":
		return 1
	}
	return 2
}
