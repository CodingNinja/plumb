package curator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/curation"
)

// "Fix Everything" (design/ideas.ai-curator.md section 2): accept every suggestion that has evidence in one step.
// Plan says what will change before anything does; Apply writes every correction to .plumb/curation.json in ONE
// atomic save and returns a receipt; Undo puts the file back as it was before that step.

// BulkWho is added after the person's name on every entry a bulk accept writes, so the corrections file itself shows
// which ones were accepted together rather than one by one.
const BulkWho = " (Fix Everything)"

// RewriteSet is the document rewrites ac-10 drafted. Fix Everything never writes a document: it asks for them to be
// proposed together as one set the person reviews as one batch.
type RewriteSet interface {
	// Pending says how many rewrites would be proposed.
	Pending(ctx context.Context, repoID string) (int, error)
	// ProposeAll proposes them as one set and says how many it proposed.
	ProposeAll(ctx context.Context, repoID string) (int, error)
}

// Bulk applies and undoes Fix Everything for a repository.
type Bulk struct {
	// Suggestions are the stored suggestions to choose from.
	Suggestions interface {
		Load(ctx context.Context, repoID string) ([]Suggestion, error)
	}
	Labels LabelStore
	// Dir keeps the receipts (plumbd's state directory).
	Dir string
	// Rewrites is optional: nil means no rewrites are proposed.
	Rewrites RewriteSet
	Now      func() time.Time
}

// BulkPlan is what Fix Everything would do, in the sheet's words: nothing has changed when you read it.
type BulkPlan struct {
	// Accepting are the suggestion ids that would be corrected.
	Accepting []string `json:"accepting"`
	// NotSure stay "not sure": the AI had no answer or quoted nothing.
	NotSure int `json:"not_sure"`
	// Removing are left for the person: they would take something away.
	Removing int `json:"removing"`
	// Rewrites is how many document rewrites would be proposed (never written).
	Rewrites int `json:"rewrites"`
}

// BulkResult is what one Fix Everything did.
type BulkResult struct {
	// Receipt names the step so Undo reverses exactly it.
	Receipt   string   `json:"receipt"`
	Corrected []string `json:"corrected"`
	// Skipped were not applied (already decided, or no longer suggested).
	Skipped []string `json:"skipped,omitempty"`
	// Rewrites is how many rewrites were proposed as one set.
	Rewrites int `json:"rewrites"`
}

func acceptable(s Suggestion) bool {
	hasFlag := false
	for _, f := range s.Flags {
		if f == FlagRemoves {
			hasFlag = true
		}
	}
	return s.Verdict != NotSure && len(s.Evidence) > 0 && !hasFlag
}

// PlanFor counts what Fix Everything would do for the given suggestions. Pass every suggestion for "everything", or
// one group's for a per-group fix.
func PlanFor(list []Suggestion) BulkPlan {
	p := BulkPlan{Accepting: []string{}}
	for _, s := range list {
		switch {
		case acceptable(s):
			p.Accepting = append(p.Accepting, s.ID)
		case s.Verdict == NotSure || len(s.Evidence) == 0:
			p.NotSure++
		default:
			p.Removing++
		}
	}
	return p
}

// Plan reads the stored suggestions and the pending rewrites. It changes nothing.
func (b Bulk) Plan(ctx context.Context, repoID string, ids []string) (BulkPlan, error) {
	all, err := b.Suggestions.Load(ctx, repoID)
	if err != nil {
		return BulkPlan{}, err
	}
	p := PlanFor(choose(all, ids))
	if b.Rewrites != nil {
		if p.Rewrites, err = b.Rewrites.Pending(ctx, repoID); err != nil {
			return BulkPlan{}, err
		}
	}
	return p, nil
}

// choose returns the suggestions with these ids, or all of them when ids is empty.
func choose(all []Suggestion, ids []string) []Suggestion {
	if len(ids) == 0 {
		return all
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []Suggestion
	for _, s := range all {
		if want[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// receipt is what Undo needs: each key's entry before the step (absent = there was none).
type receipt struct {
	Root   string       `json:"root"`
	RepoID string       `json:"repo_id"`
	Keys   []receiptKey `json:"keys"`
	At     time.Time    `json:"at"`
	Done   bool         `json:"done,omitempty"`
	Labels int          `json:"labels"`
}

type receiptKey struct {
	Kind, Subject string
	Before        *curation.Entry `json:",omitempty"`
}

// curationKind maps an attribution kind to the corrections file's kind.
func curationKind(k attribution.Kind) (string, bool) {
	switch k {
	case attribution.DocSystem, attribution.CodeSystem:
		return curation.KindMembership, true
	case attribution.SystemSourceOfTruth:
		return curation.KindSourceOfTruth, true
	case attribution.SystemSummary:
		return curation.KindSummary, true
	case attribution.DocKind:
		return curation.KindDocKind, true
	case attribution.ClaimTarget:
		return curation.KindClaimTarget, true
	case attribution.KnowledgeOwner, attribution.FindingSubject:
		return curation.KindThingOwner, true
	}
	return "", false
}

// plain is how a ref is written in the corrections file: its name for a document or file, else its id without the
// "system:" style prefix.
func plain(r attribution.Ref) string {
	if n := strings.TrimSpace(r.Name); n != "" && !strings.HasPrefix(r.ID, "system:") {
		return n
	}
	if i := strings.Index(r.ID, ":"); i >= 0 && i+1 < len(r.ID) {
		return r.ID[i+1:]
	}
	return r.ID
}

func entryFor(s Suggestion, who string, at time.Time) (curation.Entry, error) {
	kind, ok := curationKind(s.Kind)
	if !ok {
		return curation.Entry{}, fmt.Errorf("curator: %q cannot be written to the corrections file", s.Kind)
	}
	answer := curation.None
	switch {
	case s.Verdict == Confirm && s.Guess != nil:
		answer = plain(*s.Guess)
	case s.Target != nil && kind == curation.KindSummary && strings.TrimSpace(s.Target.Name) != "":
		answer = s.Target.Name
	case s.Target != nil:
		answer = plain(*s.Target)
	}
	e := curation.Entry{Kind: kind, Subject: plain(s.Subject), Answer: answer, Who: who + BulkWho, When: curation.Now(at)}
	for _, ev := range s.Evidence {
		if ev.Quote != "" {
			e.Evidence = append(e.Evidence, ev.Quote)
		} else {
			e.Evidence = append(e.Evidence, ev.Ref)
		}
	}
	if s.Provider != "" {
		e.AI = s.Provider
	}
	return e, nil
}

// Apply writes every acceptable suggestion in ids to root's .plumb/curation.json in one atomic save: if any entry is
// invalid nothing is written. Each one is also kept as a bulk label, so the quality numbers count them apart.
func (b Bulk) Apply(ctx context.Context, repoID, root, who string, ids []string) (BulkResult, error) {
	if b.Dir == "" {
		return BulkResult{}, ErrNoDir
	}
	if strings.TrimSpace(who) == "" {
		who = "person"
	}
	now := time.Now
	if b.Now != nil {
		now = b.Now
	}
	at := now()
	all, err := b.Suggestions.Load(ctx, repoID)
	if err != nil {
		return BulkResult{}, err
	}
	parsed, err := curation.Load(root)
	if err != nil {
		return BulkResult{}, err
	}
	file := parsed.File
	if file.Version == 0 {
		file.Version = curation.Version
	}
	rc := receipt{Root: root, RepoID: repoID, At: at.UTC()}
	res := BulkResult{Corrected: []string{}}
	var labels []Label
	have := map[string]bool{}
	for _, s := range choose(all, ids) {
		have[s.ID] = true
		if !acceptable(s) {
			res.Skipped = append(res.Skipped, s.ID)
			continue
		}
		e, err := entryFor(s, who, at)
		if err != nil {
			return BulkResult{}, err
		}
		k := receiptKey{Kind: e.Kind, Subject: e.Subject}
		if prev, ok := file.Lookup(e.Key()); ok {
			k.Before = &prev
		}
		if err := file.Set(e); err != nil {
			return BulkResult{}, err
		}
		l, err := LabelFromSuggestion(s, Accepted, nil, true, at)
		if err != nil {
			return BulkResult{}, err
		}
		rc.Keys = append(rc.Keys, k)
		labels = append(labels, l)
		res.Corrected = append(res.Corrected, s.ID)
	}
	for _, id := range ids {
		if !have[id] {
			res.Skipped = append(res.Skipped, id)
		}
	}
	if len(labels) == 0 {
		return res, errors.New("curator: nothing to fix: none of these suggestions has evidence and an answer")
	}
	sum := sha256.Sum256([]byte(repoID + at.Format(time.RFC3339Nano) + strings.Join(res.Corrected, ",")))
	res.Receipt = hex.EncodeToString(sum[:8])
	rc.Labels = len(labels)
	if err := b.saveReceipt(res.Receipt, rc); err != nil {
		return BulkResult{}, err
	}
	if err := curation.Save(root, &file); err != nil {
		_ = os.Remove(b.receiptPath(res.Receipt))
		return BulkResult{}, err
	}
	if err := b.Labels.Add(ctx, repoID, labels...); err != nil {
		return res, err
	}
	return res, nil
}

// ProposeRewrites proposes the drafted document rewrites as one set for the person to review together. It never
// writes a document, so it is not part of the step Undo reverses.
func (b Bulk) ProposeRewrites(ctx context.Context, repoID string) (int, error) {
	if b.Rewrites == nil {
		return 0, nil
	}
	return b.Rewrites.ProposeAll(ctx, repoID)
}

// Undo puts every entry the step wrote back as it was, in one save. Undoing twice is refused.
func (b Bulk) Undo(_ context.Context, receiptID string) error {
	rc, err := b.loadReceipt(receiptID)
	if err != nil {
		return err
	}
	if rc.Done {
		return errors.New("curator: that step was already undone")
	}
	parsed, err := curation.Load(rc.Root)
	if err != nil {
		return err
	}
	file := parsed.File
	for _, k := range rc.Keys {
		if k.Before != nil {
			if err := file.Set(*k.Before); err != nil {
				return err
			}
		} else {
			file.Remove(curation.Key{Kind: k.Kind, Subject: k.Subject})
		}
	}
	if err := curation.Save(rc.Root, &file); err != nil {
		return err
	}
	rc.Done = true
	return b.saveReceipt(receiptID, rc)
}

func (b Bulk) receiptPath(id string) string {
	return filepath.Join(b.Dir, "curator-bulk-"+filepath.Base(id)+".json")
}

func (b Bulk) saveReceipt(id string, rc receipt) error {
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(rc)
	if err != nil {
		return err
	}
	return os.WriteFile(b.receiptPath(id), data, 0o644)
}

func (b Bulk) loadReceipt(id string) (receipt, error) {
	data, err := os.ReadFile(b.receiptPath(id))
	if err != nil {
		return receipt{}, fmt.Errorf("curator: no such step to undo: %w", err)
	}
	var rc receipt
	return rc, json.Unmarshal(data, &rc)
}
