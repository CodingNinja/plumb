package ledger

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Judgments is the ledger with the judgment store on top (decisions/mp-11-judgment-store.md). It embeds the Ledger,
// so it is also a store.LedgerStore, and it adds the clock and id source a judgment needs (S14, S8).
//
// A judgment's record (who, when, which rows it replaced and what they became) is one JSON value in ledger_meta
// under "judgment:<id>": the v1 ledger schema is frozen, and Undo needs those rows.
type Judgments struct {
	*Ledger
	clock clock.Clock
	src   ids.Source
}

var (
	_ store.JudgmentStore = (*Judgments)(nil)
	_ store.LedgerStore   = (*Judgments)(nil)
)

// NewJudgments returns the judgment store over l. clk stamps every row of a unit with one time, src makes the
// judgment ids.
func NewJudgments(l *Ledger, clk clock.Clock, src ids.Source) (*Judgments, error) {
	if l == nil || clk == nil || src == nil {
		return nil, errors.New("ledger: judgments need a ledger, a clock and an id source")
	}
	return &Judgments{Ledger: l, clock: clk, src: src}, nil
}

// table describes one ledger table a judgment writes: its columns, its key, and the feed row of its rows.
type table struct {
	name   string
	cols   []string
	key    []string
	entity string // feed entity kind; empty: no feed row of its own
	idCol  string // column holding the feed entity id
}

var (
	tFinding = &table{
		name: "finding_states", entity: store.EntityFindingState, idCol: "fingerprint",
		cols: []string{
			"repo_id", "fingerprint", "actor_kind", "actor_id", "state", "reason", "evidence_hash",
			"reopen_on_change", "attested", "at", "org_id",
		},
		key: []string{"repo_id", "fingerprint", "actor_kind"},
	}
	tAttention = &table{
		name: "attention_marks", entity: store.EntityAttention, idCol: "item_key",
		cols: []string{"repo_id", "item_key", "mark", "until", "note", "seen_content_oid", "actor_kind", "actor_id", "at"},
		key:  []string{"repo_id", "actor_id", "item_key", "mark"},
	}
	tOverride = &table{
		name: "doc_overrides", entity: store.EntityDocOverride, idCol: "doc_id",
		cols: []string{
			"repo_id", "doc_id", "intent", "lifecycle", "authority_pin", "supersedes_doc_id",
			"superseded_by_doc_id", "note", "actor_kind", "actor_id", "at", "org_id",
		},
		key: []string{"repo_id", "doc_id"},
	}
	tVerification = &table{
		name: "verifications", entity: store.EntityVerification, idCol: "id",
		cols: []string{
			"id", "repo_id", "doc_id", "claim_key", "section_anchor", "verified_commit_oid",
			"doc_content_oid", "worktree_dirty", "method", "basis", "actor_kind", "actor_id", "note", "at",
			"superseded_by", "promoted_from", "org_id",
		},
		key: []string{"id"},
	}
	tDependency = &table{
		name: "verification_dependencies",
		cols: []string{
			"verification_id", "ordinal", "dep_kind", "path", "symbol_key", "literal", "fact_key",
			"content_oid", "symbol_signature_hash", "symbol_body_hash", "fact_value", "tier",
		},
		key: []string{"verification_id", "ordinal"},
	}
	tRefutation = &table{
		name: "refutations", entity: store.EntityRefutation, idCol: "id",
		cols: []string{
			"id", "repo_id", "subject_text", "predicate_text", "object_text", "pattern_key", "subject_key",
			"reason", "correct_statement", "source_claim_key", "source_doc_id", "origin", "actor_kind", "actor_id",
			"at", "revoked_at", "org_id",
		},
		key: []string{"id"},
	}
	tTripwire = &table{
		name: "decision_tripwires", entity: store.EntityDecisionTripwire, idCol: "id",
		cols: []string{"id", "repo_id", "decision_key", "kind", "pattern", "enabled", "at", "org_id", "actor_id"},
		key:  []string{"id"},
	}
	tables = map[string]*table{}
)

func init() {
	for _, t := range []*table{tFinding, tAttention, tOverride, tVerification, tDependency, tRefutation, tTripwire} {
		tables[t.name] = t
	}
}

type row = map[string]any

// entry is one row a judgment wrote: nil Before means the judgment added it.
type entry struct {
	Table  string `json:"table"`
	Before row    `json:"before,omitzero"`
	After  row    `json:"after"`
}

// record is the stored form of a judgment.
type record struct {
	ID        string             `json:"id"`
	Repo      string             `json:"repo"`
	Org       string             `json:"org"`
	Kind      store.JudgmentKind `json:"kind"`
	ActorKind actor.Kind         `json:"actor_kind"`
	ActorID   string             `json:"actor_id"`
	At        int64              `json:"at"`
	UndoneAt  int64              `json:"undone_at,omitempty"`
	Entries   []entry            `json:"entries"`
}

const judgmentKeyPrefix = "judgment:"

// decodeRecord parses a stored record and turns its JSON numbers back into int64.
func decodeRecord(raw string) (*record, error) {
	var r record
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return nil, fmt.Errorf("ledger: stored judgment: %w", err)
	}
	for i := range r.Entries {
		for _, m := range []row{r.Entries[i].Before, r.Entries[i].After} {
			for k, v := range m {
				if n, ok := v.(float64); ok {
					m[k] = int64(n)
				}
			}
		}
	}
	return &r, nil
}

func basisOf(k actor.Kind) store.Basis {
	switch k {
	case actor.Human:
		return store.BasisJudged
	case actor.Companion:
		return store.BasisDevice
	default:
		return store.BasisAttested
	}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", store.ErrInvalidJudgment, fmt.Sprintf(format, args...))
}

// UpdateJudgments implements store.JudgmentStore.
func (j *Judgments) UpdateJudgments(ctx context.Context, who actor.Actor, fn func(store.JudgmentTx) error) error {
	if who.Org == "" || who.Subject == "" || !who.Kind.Valid() {
		return fmt.Errorf("ledger: update needs an actor with org, subject and a valid kind, got %+v", who)
	}
	at := j.clock.Now().UTC().Truncate(time.Millisecond)
	return j.db.Update(ctx, func(tx *infra.Tx) error {
		u := &junit{tx: tx, who: who, src: j.src, at: at}
		defer func() { u.done = true }()
		return fn(u)
	})
}

// junit is the store.JudgmentTx of one lane unit.
type junit struct {
	tx   *infra.Tx
	who  actor.Actor
	src  ids.Source
	at   time.Time
	done bool
}

// begin checks the actor against allowed and the repository's org, and starts a record.
func (u *junit) begin(kind store.JudgmentKind, id repo.RepoID, allowed ...actor.Kind) (*record, error) {
	if u.done {
		return nil, errUnitDone
	}
	if !slices.Contains(allowed, u.who.Kind) {
		return nil, fmt.Errorf("%w: a %s cannot write a %s judgment", store.ErrActorNotAllowed, u.who.Kind, kind)
	}
	org, err := repoOrg(u.tx, id)
	if err != nil {
		return nil, err
	}
	if org != u.who.Org {
		return nil, fmt.Errorf("%w: repository %s belongs to another organisation", store.ErrActorNotAllowed, id)
	}
	return &record{
		ID: u.src.New().String(), Repo: id.String(), Org: string(org), Kind: kind,
		ActorKind: u.who.Kind, ActorID: string(u.who.Subject), At: ms(u.at),
	}, nil
}

func (u *junit) emitFor(r *record, entity, id string, op store.ChangeOp) error {
	return u.tx.Emit(store.Change{
		OrgID: r.Org, RepoID: r.Repo, EntityKind: entity, EntityID: id, Op: op, ActorID: string(u.who.Subject),
	})
}

func (u *junit) emitRow(r *record, t *table, m row, op store.ChangeOp) error {
	if t.entity == "" {
		return nil
	}
	return u.emitFor(r, t.entity, fmt.Sprint(m[t.idCol]), op)
}

// finish stores the record and emits the judgment's feed row.
func (u *junit) finish(r *record) (store.JudgmentID, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return ids.ID{}, err
	}
	if _, err := u.tx.Exec(`INSERT INTO ledger_meta(key, value) VALUES (?, ?)`, judgmentKeyPrefix+r.ID, string(raw)); err != nil {
		return ids.ID{}, err
	}
	if err := u.emitFor(r, store.EntityJudgment, r.ID, store.OpUpsert); err != nil {
		return ids.ID{}, err
	}
	return ids.Parse(r.ID)
}

func keyArgs(t *table, m row) []any {
	args := make([]any, len(t.key))
	for i, c := range t.key {
		args[i] = m[c]
	}
	return args
}

// load returns the stored row with the key of m, or nil.
func (u *junit) load(t *table, m row) (row, error) {
	where := make([]string, len(t.key))
	for i, c := range t.key {
		where[i] = c + " = ?"
	}
	vals := make([]any, len(t.cols))
	ptrs := make([]any, len(t.cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	err := u.tx.QueryRow(`SELECT `+strings.Join(t.cols, ", ")+` FROM `+t.name+` WHERE `+strings.Join(where, " AND "),
		keyArgs(t, m)...).Scan(ptrs...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(row, len(t.cols))
	for i, c := range t.cols {
		if b, ok := vals[i].([]byte); ok {
			vals[i] = string(b)
		}
		out[c] = vals[i]
	}
	return out, nil
}

func (u *junit) store(t *table, m row) error {
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(t.cols)), ", ")
	args := make([]any, len(t.cols))
	for i, c := range t.cols {
		args[i] = m[c]
	}
	_, err := u.tx.Exec(`INSERT OR REPLACE INTO `+t.name+`(`+strings.Join(t.cols, ", ")+`) VALUES (`+marks+`)`, args...)
	return err
}

// put writes m, notes what it replaced in r and emits the row's feed row. It returns the row that was there.
func (u *junit) put(r *record, t *table, m row) (before row, err error) {
	if before, err = u.load(t, m); err != nil {
		return nil, err
	}
	if err := u.store(t, m); err != nil {
		return nil, err
	}
	after, err := u.load(t, m)
	if err != nil {
		return nil, err
	}
	r.Entries = append(r.Entries, entry{Table: t.name, Before: before, After: after})
	return before, u.emitRow(r, t, after, store.OpUpsert)
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (u *junit) history(r *record, fp string, from any, to string, reason any) error {
	_, err := u.tx.Exec(`INSERT INTO finding_state_history(repo_id, fingerprint, from_state, to_state, reason,
		actor_kind, actor_id, at, org_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Repo, fp, from, to, reason, string(u.who.Kind), string(u.who.Subject), ms(u.at), r.Org)
	return err
}

// SetFindingStates implements store.JudgmentTx.
func (u *junit) SetFindingStates(id repo.RepoID, states []store.FindingStateWrite) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentFindingStates, id, actor.Human, actor.Companion, actor.Agent)
	if err != nil {
		return ids.ID{}, err
	}
	if len(states) == 0 {
		return ids.ID{}, invalid("no finding states")
	}
	seen := map[string]bool{}
	for i := range states {
		w := &states[i]
		reopen := w.Extent != store.ExtentAlways
		switch {
		case w.Fingerprint == "" || w.EvidenceHash == "":
			return ids.ID{}, invalid("a finding state needs a fingerprint and an evidence hash")
		case !w.State.Valid():
			return ids.ID{}, invalid("unknown finding state %q", w.State)
		case w.Extent != "" && w.Extent != store.ExtentUntilChanged && w.Extent != store.ExtentAlways:
			return ids.ID{}, invalid("unknown extent %q", w.Extent)
		case seen[w.Fingerprint]:
			return ids.ID{}, invalid("finding %s is set twice", w.Fingerprint)
		case u.who.Kind == actor.Companion && w.State == store.FindingVerifiedCorrect && !reopen:
			return ids.ID{}, invalid("a device's verified_correct must reopen on change")
		case u.who.Kind == actor.Companion && (w.State == store.FindingDismissed || w.State == store.FindingIntentional) && w.Reason == "":
			return ids.ID{}, invalid("a device's %s needs a reason", w.State)
		}
		seen[w.Fingerprint] = true
		m := row{
			"repo_id": r.Repo, "fingerprint": w.Fingerprint, "actor_kind": string(u.who.Kind),
			"actor_id": string(u.who.Subject), "state": string(w.State), "reason": nz(w.Reason),
			"evidence_hash": w.EvidenceHash, "reopen_on_change": b2i(reopen), "attested": b2i(u.who.Kind == actor.Agent),
			"at": ms(u.at), "org_id": r.Org,
		}
		before, err := u.put(r, tFinding, m)
		if err != nil {
			return ids.ID{}, err
		}
		var from any
		if before != nil {
			from = before["state"]
		}
		if err := u.history(r, w.Fingerprint, from, string(w.State), nz(w.Reason)); err != nil {
			return ids.ID{}, err
		}
	}
	return u.finish(r)
}

// MarkAttention implements store.JudgmentTx.
func (u *junit) MarkAttention(id repo.RepoID, items []string, mark store.AttentionMark, until time.Time) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentAttention, id, actor.Human, actor.Companion)
	if err != nil {
		return ids.ID{}, err
	}
	if len(items) == 0 || !mark.Valid() {
		return ids.ID{}, invalid("attention needs items and a known mark, got %d items and %q", len(items), mark)
	}
	var untilMS any
	if !until.IsZero() {
		untilMS = ms(until)
	}
	for _, item := range slices.Compact(slices.Sorted(slices.Values(items))) {
		if item == "" {
			return ids.ID{}, invalid("an attention item id is empty")
		}
		m := row{
			"repo_id": r.Repo, "item_key": item, "mark": string(mark), "until": untilMS, "note": nil,
			"seen_content_oid": nil, "actor_kind": string(u.who.Kind), "actor_id": string(u.who.Subject), "at": ms(u.at),
		}
		if _, err := u.put(r, tAttention, m); err != nil {
			return ids.ID{}, err
		}
	}
	return u.finish(r)
}

// OverrideDoc implements store.JudgmentTx.
func (u *junit) OverrideDoc(id repo.RepoID, doc core.DocUID, o *store.DocOverride) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentDocOverride, id, actor.Human)
	if err != nil {
		return ids.ID{}, err
	}
	if doc.IsZero() || !o.AuthorityPin.Valid() {
		return ids.ID{}, invalid("an override needs a document and a known authority pin, got %q", o.AuthorityPin)
	}
	docArg := func(d core.DocUID) any {
		if d.IsZero() {
			return nil
		}
		return d.String()
	}
	m := row{
		"repo_id": r.Repo, "doc_id": doc.String(), "intent": nz(o.Intent), "lifecycle": nz(o.Lifecycle),
		"authority_pin": nz(string(o.AuthorityPin)), "supersedes_doc_id": docArg(o.Supersedes),
		"superseded_by_doc_id": docArg(o.SupersededBy), "note": nz(o.Note), "actor_kind": string(u.who.Kind),
		"actor_id": string(u.who.Subject), "at": ms(u.at), "org_id": r.Org,
	}
	if _, err := u.put(r, tOverride, m); err != nil {
		return ids.ID{}, err
	}
	return u.finish(r)
}

// RecordVerification implements store.JudgmentTx.
func (u *junit) RecordVerification(id repo.RepoID, v *store.VerificationWrite) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentVerification, id, actor.Human, actor.Agent)
	if err != nil {
		return ids.ID{}, err
	}
	if v.Doc.IsZero() || v.CommitOID == "" || v.DocContentOID == "" {
		return ids.ID{}, invalid("a verification needs a document, a commit and the document's content oid")
	}
	for i := range v.Deps {
		d := &v.Deps[i]
		if !slices.Contains(store.DependencyKinds, d.Kind) || d.Tier == "" {
			return ids.ID{}, invalid("dependency %d needs a known kind and a tier, got %q/%q", i, d.Kind, d.Tier)
		}
	}
	method := "human_review"
	if u.who.Kind == actor.Agent {
		method = "agent_attested"
	}
	basis := basisOf(u.who.Kind)
	m := row{
		"id": r.ID, "repo_id": r.Repo, "doc_id": v.Doc.String(), "claim_key": nz(v.ClaimKey),
		"section_anchor": nz(v.SectionAnchor), "verified_commit_oid": v.CommitOID, "doc_content_oid": v.DocContentOID,
		"worktree_dirty": b2i(v.WorktreeDirty), "method": method, "basis": string(basis),
		"actor_kind": string(u.who.Kind), "actor_id": string(u.who.Subject), "note": nz(v.Note), "at": ms(u.at),
		"superseded_by": nil, "promoted_from": nil, "org_id": r.Org,
	}
	if _, err := u.put(r, tVerification, m); err != nil {
		return ids.ID{}, err
	}
	for i := range v.Deps {
		d := &v.Deps[i]
		dm := row{
			"verification_id": r.ID, "ordinal": int64(i), "dep_kind": d.Kind, "path": nz(d.Path),
			"symbol_key": nz(d.SymbolKey), "literal": nz(d.Literal), "fact_key": nz(d.FactKey),
			"content_oid": nz(d.ContentOID), "symbol_signature_hash": nz(d.SymbolSignatureHash),
			"symbol_body_hash": nz(d.SymbolBodyHash), "fact_value": nz(d.FactValue), "tier": d.Tier,
		}
		if _, err := u.put(r, tDependency, dm); err != nil {
			return ids.ID{}, err
		}
	}
	return u.finish(r)
}

// norm is the §9.1.1 normalisation of a refutation's text: lower case with single spaces.
func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func sha(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// RecordRefutation implements store.JudgmentTx.
func (u *junit) RecordRefutation(id repo.RepoID, rf *store.RefutationWrite) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentRefutation, id, actor.Human)
	if err != nil {
		return ids.ID{}, err
	}
	if norm(rf.Subject) == "" || norm(rf.Predicate) == "" || norm(rf.Object) == "" || strings.TrimSpace(rf.Reason) == "" {
		return ids.ID{}, invalid("a refutation needs a subject, a predicate, an object and a reason")
	}
	origin := "manual"
	if rf.ClaimID != "" {
		origin = "claim"
	}
	m := row{
		"id": r.ID, "repo_id": r.Repo, "subject_text": rf.Subject, "predicate_text": rf.Predicate,
		"object_text": rf.Object, "pattern_key": sha(norm(rf.Subject), norm(rf.Predicate), norm(rf.Object)),
		"subject_key": sha(norm(rf.Subject)), "reason": rf.Reason, "correct_statement": nz(rf.CorrectStatement),
		"source_claim_key": nz(rf.ClaimID), "source_doc_id": nil, "origin": origin,
		"actor_kind": string(u.who.Kind), "actor_id": string(u.who.Subject), "at": ms(u.at), "revoked_at": nil,
		"org_id": r.Org,
	}
	if _, err := u.put(r, tRefutation, m); err != nil {
		return ids.ID{}, err
	}
	return u.finish(r)
}

// SetDecisionWatch implements store.JudgmentTx.
func (u *junit) SetDecisionWatch(id repo.RepoID, w *store.DecisionWatchWrite) (store.JudgmentID, error) {
	r, err := u.begin(store.JudgmentDecisionWatch, id, actor.Human)
	if err != nil {
		return ids.ID{}, err
	}
	switch w.Kind {
	case "package", "import", "keyword", "path_glob":
	default:
		return ids.ID{}, invalid("a decision watch needs a known kind, got %q", w.Kind)
	}
	if w.ID == "" || w.DecisionKey == "" || strings.TrimSpace(w.Pattern) == "" {
		return ids.ID{}, invalid("a decision watch needs an id, a decision and a pattern")
	}
	// The id is global in the ledger, so a row of another repository with this id must never be replaced.
	if cur, err := u.load(tTripwire, row{"id": w.ID}); err != nil {
		return ids.ID{}, err
	} else if cur != nil && cur["repo_id"] != r.Repo {
		return ids.ID{}, invalid("watch %s belongs to another repository", w.ID)
	}
	m := row{
		"id": w.ID, "repo_id": r.Repo, "decision_key": w.DecisionKey, "kind": w.Kind, "pattern": w.Pattern,
		"enabled": b2i(w.Enabled), "at": ms(u.at), "org_id": r.Org, "actor_id": string(u.who.Subject),
	}
	if _, err := u.put(r, tTripwire, m); err != nil {
		return ids.ID{}, err
	}
	return u.finish(r)
}

func rowsEqual(a, b row) bool {
	x, err1 := json.Marshal(a, json.Deterministic(true))
	y, err2 := json.Marshal(b, json.Deterministic(true))
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// Undo implements store.JudgmentTx.
func (u *junit) Undo(id store.JudgmentID) error {
	if u.done {
		return errUnitDone
	}
	var raw string
	switch err := u.tx.QueryRow(`SELECT value FROM ledger_meta WHERE key = ?`, judgmentKeyPrefix+id.String()).Scan(&raw); {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%w: judgment %s", store.ErrNotFound, id)
	case err != nil:
		return err
	}
	r, err := decodeRecord(raw)
	if err != nil {
		return err
	}
	if string(u.who.Org) != r.Org || (u.who.Kind != actor.Human && u.who.Kind != r.ActorKind) {
		return fmt.Errorf("%w: a %s cannot undo a %s judgment", store.ErrActorNotAllowed, u.who.Kind, r.ActorKind)
	}
	if r.UndoneAt != 0 {
		return fmt.Errorf("%w: judgment %s was already undone", store.ErrConflict, id)
	}
	for i := range r.Entries {
		e := &r.Entries[i]
		// A revoke deleted its row (After is nil): the row must still be gone.
		want := e.After
		if want == nil {
			want = e.Before
		}
		cur, err := u.load(tables[e.Table], want)
		if err != nil {
			return err
		}
		if e.After == nil {
			if cur != nil {
				return fmt.Errorf("%w: a later judgment restored a %s row of %s", store.ErrConflict, e.Table, id)
			}
		} else if !rowsEqual(cur, e.After) {
			return fmt.Errorf("%w: a later judgment changed a %s row of %s", store.ErrConflict, e.Table, id)
		}
	}
	for i := len(r.Entries) - 1; i >= 0; i-- {
		e := &r.Entries[i]
		t := tables[e.Table]
		if e.Before == nil {
			where := make([]string, len(t.key))
			for k, c := range t.key {
				where[k] = c + " = ?"
			}
			if _, err := u.tx.Exec(`DELETE FROM `+t.name+` WHERE `+strings.Join(where, " AND "), keyArgs(t, e.After)...); err != nil {
				return err
			}
		} else if err := u.store(t, e.Before); err != nil {
			return err
		}
		if t == tFinding {
			to := "reverted"
			var reason any
			if e.Before != nil {
				to, reason = fmt.Sprint(e.Before["state"]), e.Before["reason"]
			}
			if err := u.history(r, fmt.Sprint(e.After["fingerprint"]), e.After["state"], to, reason); err != nil {
				return err
			}
		}
		op := store.OpUpsert
		shown := e.Before
		if e.Before == nil {
			op, shown = store.OpDelete, e.After
		}
		if err := u.emitRow(r, t, shown, op); err != nil {
			return err
		}
	}
	r.UndoneAt = ms(u.at)
	out, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := u.tx.Exec(`UPDATE ledger_meta SET value = ? WHERE key = ?`, string(out), judgmentKeyPrefix+r.ID); err != nil {
		return err
	}
	return u.emitFor(r, store.EntityJudgment, r.ID, store.OpUpsert)
}

const watchingKey = "watching_paused"

// settingsOf parses the settings JSON of a repository.
func settingsOf(raw string) (map[string]jsontext.Value, error) {
	m := map[string]jsontext.Value{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("ledger: stored repository settings: %w", err)
	}
	return m, nil
}

// SetRepositoryWatching implements store.JudgmentTx.
func (u *junit) SetRepositoryWatching(id repo.RepoID, paused bool) error {
	r, err := u.begin("settings", id, actor.Human)
	if err != nil {
		return err
	}
	var raw string
	if err := u.tx.QueryRow(`SELECT settings FROM repositories WHERE id = ?`, id.String()).Scan(&raw); err != nil {
		return err
	}
	m, err := settingsOf(raw)
	if err != nil {
		return err
	}
	if string(m[watchingKey]) == strconv.FormatBool(paused) || (!paused && m[watchingKey] == nil) {
		return nil
	}
	m[watchingKey] = jsontext.Value(strconv.FormatBool(paused))
	out, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := u.tx.Exec(`UPDATE repositories SET settings = ? WHERE id = ?`, string(out), id.String()); err != nil {
		return err
	}
	return u.emitFor(r, EntityRepository, id.String(), store.OpUpsert)
}

// valuesKey holds the user layer of the repository's service settings in the settings column.
const valuesKey = "values"

// SetRepositorySettings implements store.JudgmentTx.
func (u *junit) SetRepositorySettings(id repo.RepoID, values []byte) error {
	r, err := u.begin("settings", id, actor.Human)
	if err != nil {
		return err
	}
	var raw string
	if err := u.tx.QueryRow(`SELECT settings FROM repositories WHERE id = ?`, id.String()).Scan(&raw); err != nil {
		return err
	}
	m, err := settingsOf(raw)
	if err != nil {
		return err
	}
	if len(values) == 0 || string(values) == "{}" {
		if m[valuesKey] == nil {
			return nil
		}
		delete(m, valuesKey)
	} else {
		v := jsontext.Value(values)
		if !v.IsValid() || v.Kind() != '{' {
			return fmt.Errorf("ledger: repository settings values are not a JSON object")
		}
		if string(m[valuesKey]) == string(values) {
			return nil
		}
		m[valuesKey] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := u.tx.Exec(`UPDATE repositories SET settings = ? WHERE id = ?`, string(out), id.String()); err != nil {
		return err
	}
	return u.emitFor(r, EntityRepository, id.String(), store.OpUpsert)
}

// SetRepositoryName implements store.JudgmentTx.
func (u *junit) SetRepositoryName(id repo.RepoID, name string) error {
	r, err := u.begin("settings", id, actor.Human)
	if err != nil {
		return err
	}
	res, err := u.tx.Exec(`UPDATE repositories SET display_name = ? WHERE id = ? AND display_name <> ?`, name, id.String(), name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	return u.emitFor(r, EntityRepository, id.String(), store.OpUpsert)
}

// RepositorySettings implements store.JudgmentStore.
func (j *Judgments) RepositorySettings(ctx context.Context, id repo.RepoID) (store.RepositorySettings, error) {
	var raw string
	err := j.db.Readers().QueryRowContext(ctx, `SELECT settings FROM repositories WHERE id = ?`, id.String()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return store.RepositorySettings{}, notFound(id)
	}
	if err != nil {
		return store.RepositorySettings{}, err
	}
	m, err := settingsOf(raw)
	if err != nil {
		return store.RepositorySettings{}, err
	}
	out := store.RepositorySettings{WatchingPaused: string(m[watchingKey]) == "true"}
	if v := m[valuesKey]; v != nil {
		out.Values = []byte(v)
	}
	return out, nil
}

// Judgment implements store.JudgmentStore.
func (j *Judgments) Judgment(ctx context.Context, id store.JudgmentID) (store.Judgment, error) {
	var raw string
	err := j.db.Readers().QueryRowContext(ctx, `SELECT value FROM ledger_meta WHERE key = ?`, judgmentKeyPrefix+id.String()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Judgment{}, fmt.Errorf("%w: judgment %s", store.ErrNotFound, id)
	}
	if err != nil {
		return store.Judgment{}, err
	}
	r, err := decodeRecord(raw)
	if err != nil {
		return store.Judgment{}, err
	}
	rid, err := ids.Parse(r.Repo)
	if err != nil {
		return store.Judgment{}, fmt.Errorf("ledger: stored judgment repo: %w", err)
	}
	out := store.Judgment{
		ID: id, Repo: rid, Kind: r.Kind, Basis: basisOf(r.ActorKind),
		Actor: actor.Actor{Org: actor.OrgID(r.Org), Subject: actor.SubjectID(r.ActorID), Kind: r.ActorKind},
		At:    time.UnixMilli(r.At).UTC(), Rows: len(r.Entries),
	}
	if r.UndoneAt != 0 {
		out.Undone, out.UndoneAt = true, time.UnixMilli(r.UndoneAt).UTC()
	}
	return out, nil
}

// pageCursor encodes and decodes the cursors of the judgment lists: a prefix naming the list and the last row's sort
// key (S8, S9); a cursor of another list is refused.
func pageCursor(prefix string, parts ...string) store.Cursor {
	return store.Cursor(prefix + base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, "\x00"))))
}

func parseCursor(prefix string, c store.Cursor, n int) ([]string, error) {
	enc, ok := strings.CutPrefix(string(c), prefix)
	if ok {
		if raw, err := base64.RawURLEncoding.DecodeString(enc); err == nil {
			if parts := strings.Split(string(raw), "\x00"); len(parts) == n {
				return parts, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(c))
}

const (
	findingCursor      = "jf1."
	verificationCursor = "jv1."
	refutationCursor   = "jr1."
)

func tm(v int64) time.Time { return time.UnixMilli(v).UTC() }

func ptr(s sql.NullString) string { return s.String }

// FindingStates implements store.JudgmentStore.
func (j *Judgments) FindingStates(ctx context.Context, id repo.RepoID, page store.Page) ([]store.FindingStateRecord, store.Cursor, error) {
	page = page.Normalize()
	q := `SELECT fingerprint, actor_kind, actor_id, org_id, state, reason, evidence_hash, reopen_on_change, attested, at
		FROM finding_states WHERE repo_id = ?`
	args := []any{id.String()}
	if page.Cursor != "" {
		p, err := parseCursor(findingCursor, page.Cursor, 2)
		if err != nil {
			return nil, "", err
		}
		q += ` AND (fingerprint, actor_kind) > (?, ?)`
		args = append(args, p[0], p[1])
	}
	rows, err := j.db.Readers().QueryContext(ctx, q+` ORDER BY fingerprint, actor_kind LIMIT ?`, append(args, page.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []store.FindingStateRecord
	var kinds []string
	for rows.Next() {
		var (
			f              store.FindingStateRecord
			kind, sub, org string
			state          string
			reason         sql.NullString
			reopen, att    bool
			at             int64
		)
		if err := rows.Scan(&f.Fingerprint, &kind, &sub, &org, &state, &reason, &f.EvidenceHash, &reopen, &att, &at); err != nil {
			return nil, "", err
		}
		f.State, f.Reason, f.Attested, f.At = store.FindingState(state), ptr(reason), att, tm(at)
		f.Extent = store.ExtentAlways
		if reopen {
			f.Extent = store.ExtentUntilChanged
		}
		f.Actor = actor.Actor{Org: actor.OrgID(org), Subject: actor.SubjectID(sub), Kind: actor.Kind(kind)}
		out, kinds = append(out, f), append(kinds, kind)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) <= page.Limit {
		return out, "", nil
	}
	last := page.Limit - 1
	return out[:page.Limit], pageCursor(findingCursor, out[last].Fingerprint, kinds[last]), nil
}

// Verifications implements store.JudgmentStore.
func (j *Judgments) Verifications(ctx context.Context, id repo.RepoID, doc core.DocUID, page store.Page) ([]store.Verification, store.Cursor, error) {
	page = page.Normalize()
	q := `SELECT id, verified_commit_oid, doc_content_oid, worktree_dirty, claim_key, section_anchor, basis,
		actor_kind, actor_id, org_id, note, at FROM verifications WHERE repo_id = ? AND doc_id = ?`
	args := []any{id.String(), doc.String()}
	if page.Cursor != "" {
		p, err := parseCursor(verificationCursor, page.Cursor, 2)
		if err != nil {
			return nil, "", err
		}
		at, err := strconv.ParseInt(p[0], 10, 64)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(page.Cursor))
		}
		q += ` AND (at, id) < (?, ?)`
		args = append(args, at, p[1])
	}
	rows, err := j.db.Readers().QueryContext(ctx, q+` ORDER BY at DESC, id DESC LIMIT ?`, append(args, page.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	var out []store.Verification
	for rows.Next() {
		var (
			v                          store.Verification
			vid, basis, kind, sub, org string
			claim, section, note       sql.NullString
			at                         int64
		)
		if err := rows.Scan(&vid, &v.CommitOID, &v.DocContentOID, &v.WorktreeDirty, &claim, &section, &basis, &kind, &sub, &org, &note, &at); err != nil {
			_ = rows.Close()
			return nil, "", err
		}
		pid, err := ids.Parse(vid)
		if err != nil {
			_ = rows.Close()
			return nil, "", fmt.Errorf("ledger: stored verification id: %w", err)
		}
		v.ID, v.Doc, v.ClaimKey, v.SectionAnchor, v.Basis = pid, doc, ptr(claim), ptr(section), store.Basis(basis)
		v.Note, v.At = ptr(note), tm(at)
		v.Actor = actor.Actor{Org: actor.OrgID(org), Subject: actor.SubjectID(sub), Kind: actor.Kind(kind)}
		out = append(out, v)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, "", err
	}
	var next store.Cursor
	if len(out) > page.Limit {
		out = out[:page.Limit]
		last := out[len(out)-1]
		next = pageCursor(verificationCursor, strconv.FormatInt(ms(last.At), 10), last.ID.String())
	}
	for i := range out {
		if out[i].Deps, err = j.dependencies(ctx, out[i].ID); err != nil {
			return nil, "", err
		}
	}
	return out, next, nil
}

func (j *Judgments) dependencies(ctx context.Context, id store.JudgmentID) ([]store.VerificationDependency, error) {
	rows, err := j.db.Readers().QueryContext(ctx, `SELECT dep_kind, path, symbol_key, literal, fact_key, content_oid,
		symbol_signature_hash, symbol_body_hash, fact_value, tier FROM verification_dependencies
		WHERE verification_id = ? ORDER BY ordinal`, id.String())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.VerificationDependency
	for rows.Next() {
		var d store.VerificationDependency
		var path, sym, lit, fact, oid, sig, body, val sql.NullString
		if err := rows.Scan(&d.Kind, &path, &sym, &lit, &fact, &oid, &sig, &body, &val, &d.Tier); err != nil {
			return nil, err
		}
		d.Path, d.SymbolKey, d.Literal, d.FactKey, d.ContentOID = ptr(path), ptr(sym), ptr(lit), ptr(fact), ptr(oid)
		d.SymbolSignatureHash, d.SymbolBodyHash, d.FactValue = ptr(sig), ptr(body), ptr(val)
		out = append(out, d)
	}
	return out, rows.Err()
}

// Refutations implements store.JudgmentStore.
func (j *Judgments) Refutations(ctx context.Context, id repo.RepoID, page store.Page) ([]store.Refutation, store.Cursor, error) {
	page = page.Normalize()
	q := `SELECT id, subject_text, predicate_text, object_text, pattern_key, reason, correct_statement,
		source_claim_key, actor_kind, actor_id, org_id, at FROM refutations WHERE repo_id = ? AND revoked_at IS NULL`
	args := []any{id.String()}
	if page.Cursor != "" {
		p, err := parseCursor(refutationCursor, page.Cursor, 2)
		if err != nil {
			return nil, "", err
		}
		at, err := strconv.ParseInt(p[0], 10, 64)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(page.Cursor))
		}
		q += ` AND (at, id) > (?, ?)`
		args = append(args, at, p[1])
	}
	rows, err := j.db.Readers().QueryContext(ctx, q+` ORDER BY at, id LIMIT ?`, append(args, page.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []store.Refutation
	for rows.Next() {
		var (
			f                   store.Refutation
			rid, kind, sub, org string
			correct, claim      sql.NullString
			at                  int64
		)
		if err := rows.Scan(&rid, &f.Subject, &f.Predicate, &f.Object, &f.PatternKey, &f.Reason, &correct, &claim, &kind, &sub, &org, &at); err != nil {
			return nil, "", err
		}
		pid, err := ids.Parse(rid)
		if err != nil {
			return nil, "", fmt.Errorf("ledger: stored refutation id: %w", err)
		}
		f.ID, f.CorrectStatement, f.ClaimID, f.At = pid, ptr(correct), ptr(claim), tm(at)
		f.Actor = actor.Actor{Org: actor.OrgID(org), Subject: actor.SubjectID(sub), Kind: actor.Kind(kind)}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) <= page.Limit {
		return out, "", nil
	}
	out = out[:page.Limit]
	last := out[len(out)-1]
	return out, pageCursor(refutationCursor, strconv.FormatInt(ms(last.At), 10), last.ID.String()), nil
}

// DocOverride implements store.JudgmentStore.
func (j *Judgments) DocOverride(ctx context.Context, id repo.RepoID, doc core.DocUID) (store.DocOverride, error) {
	var intent, life, pin, sup, supBy, note sql.NullString
	err := j.db.Readers().QueryRowContext(ctx, `SELECT intent, lifecycle, authority_pin, supersedes_doc_id,
		superseded_by_doc_id, note FROM doc_overrides WHERE repo_id = ? AND doc_id = ?`, id.String(), doc.String()).
		Scan(&intent, &life, &pin, &sup, &supBy, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return store.DocOverride{}, fmt.Errorf("%w: override of %s", store.ErrNotFound, doc)
	}
	if err != nil {
		return store.DocOverride{}, err
	}
	o := store.DocOverride{
		Intent: ptr(intent), Lifecycle: ptr(life), AuthorityPin: store.AuthorityPin(ptr(pin)), Note: ptr(note),
	}
	for _, f := range []struct {
		from sql.NullString
		to   *core.DocUID
	}{{sup, &o.Supersedes}, {supBy, &o.SupersededBy}} {
		if f.from.Valid {
			if *f.to, err = core.ParseDocUID(f.from.String); err != nil {
				return store.DocOverride{}, fmt.Errorf("ledger: stored override: %w", err)
			}
		}
	}
	return o, nil
}
