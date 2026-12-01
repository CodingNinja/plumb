package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"

	"plumb.app/backend/internal/demo/world"
)

// loadLedger maps the ledger seeds to verifications by doc path and to judgments.
func (b *builder) loadLedger() error {
	b.verifs = map[string]*verification{}
	rc := b.repoByName("telltale")
	if rc == nil {
		return errors.New("the telltale repo is needed for the ledger seeds")
	}
	for si := range b.fx.seeds {
		s := &b.fx.seeds[si]
		pathOf := map[string]string{}
		for _, a := range s.DocAnchors {
			pathOf[a.DocID] = a.Path
		}
		doc := func(id string) (*docCtx, error) {
			p, ok := pathOf[id]
			if !ok {
				return nil, fmt.Errorf("ledger-seed/%s: doc %s has no anchor", s.Scenario, id)
			}
			dc := rc.byPath[p]
			if dc == nil {
				return nil, fmt.Errorf("ledger-seed/%s: doc %s is not in the telltale snapshot", s.Scenario, p)
			}
			return dc, nil
		}
		add := func(kind, state, key string, row *seedRow, docID string, note string, attested bool) error {
			dc, err := doc(docID)
			if err != nil {
				return err
			}
			name := row.ActorID
			if name == "" {
				name = "a reviewer"
			}
			b.w.judgments = append(b.w.judgments, world.Judgment{
				ID: "j_" + hashHex(12, s.Scenario, kind, key, row.ID), RepoID: rc.id, DocID: dc.d.ID, Kind: kind, State: state,
				At: epoch(row.At), Actor: world.Actor{Kind: row.ActorKind, Name: name}, Basis: judgedBasis(row), Note: note,
				Commit: row.VerifiedCommit, Scenario: s.Scenario, Attested: attested,
			})
			return nil
		}
		for i, r := range s.FindingStates {
			if err := add("finding_state", r.State, strconv.Itoa(i), r, r.DocID, r.Reason, r.Attested == 1); err != nil {
				return err
			}
		}
		for i, r := range s.Verifications {
			dc, err := doc(r.DocID)
			if err != nil {
				return err
			}
			v := &verification{At: epoch(r.At), Commit: r.VerifiedCommit, By: r.ActorID, Method: r.Method, Note: r.Note}
			for _, dep := range s.Dependencies {
				if dep.Verification == r.ID && dep.Kind == "literal" {
					v.Literal, v.LitFile = dep.Literal, dep.Path
				}
			}
			b.verifs[dc.raw.Path] = v
			if err := add("verification", "verified", strconv.Itoa(i), r, r.DocID, r.Note, false); err != nil {
				return err
			}
		}
		for i, r := range s.DocOverrides {
			if err := add("doc_override", r.Pin, strconv.Itoa(i), r, r.DocID, r.Note, false); err != nil {
				return err
			}
		}
		for i, r := range s.Refutations {
			note := fmt.Sprintf("%s · %s · %s. %s", r.Subject, r.Predicate, r.Object, r.Reason)
			if err := add("refutation", "refuted", strconv.Itoa(i), r, r.SourceDocID, note, false); err != nil {
				return err
			}
		}
	}
	sort.SliceStable(b.w.judgments, func(i, j int) bool {
		x, y := b.w.judgments[i], b.w.judgments[j]
		if !x.At.Equal(y.At) {
			return x.At.Before(y.At)
		}
		return x.ID < y.ID
	})
	return nil
}

func judgedBasis(r *seedRow) string {
	if r.Basis != "" {
		return r.Basis
	}
	return "judged"
}

func (b *builder) repoByName(name string) *repoCtx {
	for _, rc := range b.repos {
		if rc.spec.name == name {
			return rc
		}
	}
	return nil
}
