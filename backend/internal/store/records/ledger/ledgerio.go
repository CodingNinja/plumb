package ledger

// The portable ledger (an-03): the rows of every human-judgment table, read for ledger.export and written by
// ledger.import. This file holds the table catalogue and the SQL; internal/ledgerio owns the JSON Lines format and
// the import policy (which repository a row goes to, which judgment wins), so nothing outside this package sees SQL.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// ColType is how a portable column is stored: TEXT, INTEGER or BLOB (STRICT tables, APP_DESIGN §9.4).
type ColType uint8

// The column types.
const (
	ColText ColType = iota
	ColInt
	ColBlob
)

// PortableColumn is one column of a portable table.
type PortableColumn struct {
	Name string
	Type ColType
}

// PortableTable is one human-judgment table of the ledger as ledger.export writes it.
type PortableTable struct {
	// Name is the table, and the "kind" of its lines in an export.
	Name string
	// Cols are the columns in export order.
	Cols []PortableColumn
	// Key is the primary key; nil means the table has none worth keeping (finding_state_history, whose INTEGER id
	// never leaves the database): a row is then the same row when every column is equal.
	Key []string
	// Times are the columns whose largest value is when the judgment was last changed: of two different rows
	// with one key, the one with the later time is the newer judgment. Nil: the row never changes once written
	// (an anchor, a verification's dependency).
	Times []string
	// Doc names the column holding the document the judgment is about ("": none, or not a judgment of its own).
	Doc string
	// Entity is the change-feed entity kind of the table's rows, and IDCol the column holding the entity id
	// ("": the table has no feed rows of its own).
	Entity, IDCol string
	// where limits the rows that are judgments (doc_aliases: only the ones a person made).
	where string
	// repoExpr is the SQL expression of the row's repository (repo_id, or the parent row's).
	repoExpr string
}

// HasCol reports whether the table has the column.
func (t *PortableTable) HasCol(name string) bool {
	return slices.ContainsFunc(t.Cols, func(c PortableColumn) bool { return c.Name == name })
}

func cols(spec string) []PortableColumn {
	var out []PortableColumn
	for f := range strings.FieldsSeq(spec) {
		name, typ, _ := strings.Cut(f, ":")
		c := PortableColumn{Name: name}
		switch typ {
		case "i":
			c.Type = ColInt
		case "b":
			c.Type = ColBlob
		}
		out = append(out, c)
	}
	return out
}

// portable is the catalogue in export order: anchors first (an import can name a conflict's document from them),
// a verification before its dependencies.
var portable = []*PortableTable{
	{
		Name: "doc_anchors", Entity: store.EntityDocAnchor, IDCol: "doc_id",
		Cols: cols("repo_id doc_id path content_oid normalized_sha256 minhash_sig:b captured_at:i"),
		Key:  []string{"repo_id", "doc_id", "captured_at"},
	},
	{
		Name: "doc_aliases", Entity: store.EntityDocAlias, IDCol: "alias_doc_id", where: "method = 'user'",
		Cols: cols("repo_id alias_doc_id canonical_doc_id reason method at:i org_id actor_id"),
		Key:  []string{"repo_id", "alias_doc_id"}, Times: []string{"at"},
	},
	{
		Name: "finding_states", Entity: store.EntityFindingState, IDCol: "fingerprint",
		Cols: cols("repo_id fingerprint actor_kind actor_id state reason evidence_hash reopen_on_change:i attested:i at:i org_id"),
		Key:  []string{"repo_id", "fingerprint", "actor_kind"}, Times: []string{"at"},
	},
	{
		Name: "finding_state_history",
		Cols: cols("repo_id fingerprint from_state to_state reason actor_kind actor_id at:i org_id"),
	},
	{
		Name: "suppressions", Entity: "suppression", IDCol: "id", Doc: "doc_id",
		Cols: cols("id repo_id rule_id category doc_id path_glob intent reason actor_kind at:i expires_at:i org_id actor_id"),
		Key:  []string{"id"}, Times: []string{"at"},
	},
	{
		Name: "doc_overrides", Entity: store.EntityDocOverride, IDCol: "doc_id", Doc: "doc_id",
		Cols: cols("repo_id doc_id intent lifecycle authority_pin supersedes_doc_id superseded_by_doc_id note actor_kind actor_id at:i org_id"),
		Key:  []string{"repo_id", "doc_id"}, Times: []string{"at"},
	},
	{
		Name: "subsystem_overrides", Entity: "subsystem_override", IDCol: "id",
		Cols: cols("id repo_id op subsystem_key value actor_kind actor_id at:i org_id"),
		Key:  []string{"id"}, Times: []string{"at"},
	},
	{
		Name: "verifications", Entity: store.EntityVerification, IDCol: "id", Doc: "doc_id",
		Cols: cols("id repo_id doc_id claim_key section_anchor verified_commit_oid doc_content_oid worktree_dirty:i method basis " +
			"actor_kind actor_id note at:i superseded_by promoted_from org_id"),
		Key: []string{"id"}, Times: []string{"at"},
	},
	{
		Name:     "verification_dependencies",
		repoExpr: "(SELECT v.repo_id FROM verifications v WHERE v.id = verification_id)",
		Cols: cols("verification_id ordinal:i dep_kind path symbol_key literal fact_key content_oid symbol_signature_hash " +
			"symbol_body_hash fact_value tier"),
		Key: []string{"verification_id", "ordinal"},
	},
	{
		Name: "directive_confirmations", Entity: "directive_confirmation", IDCol: "directive_key",
		Cols: cols("repo_id directive_key confirmed_at:i note org_id actor_id"),
		Key:  []string{"repo_id", "directive_key"}, Times: []string{"confirmed_at"},
	},
	{
		Name: "decision_tripwires", Entity: store.EntityDecisionTripwire, IDCol: "id",
		Cols: cols("id repo_id decision_key kind pattern enabled:i at:i org_id actor_id"),
		Key:  []string{"id"}, Times: []string{"at"},
	},
	{
		Name: "refutations", Entity: store.EntityRefutation, IDCol: "id", Doc: "source_doc_id",
		Cols: cols("id repo_id subject_text predicate_text object_text pattern_key subject_key reason correct_statement " +
			"source_claim_key source_doc_id origin actor_kind actor_id at:i revoked_at:i org_id"),
		Key: []string{"id"}, Times: []string{"at", "revoked_at"},
	},
	{
		Name: "attention_marks", Entity: store.EntityAttention, IDCol: "item_key",
		Cols: cols("repo_id item_key mark until:i note seen_content_oid actor_kind actor_id at:i"),
		Key:  []string{"repo_id", "actor_id", "item_key", "mark"}, Times: []string{"at"},
	},
	{
		Name: "inbox_marks", Entity: "inbox_mark", IDCol: "doc_id", Doc: "doc_id",
		Cols: cols("repo_id doc_id seen_content_oid at:i actor_id"),
		Key:  []string{"repo_id", "actor_id", "doc_id"}, Times: []string{"at"},
	},
	{
		Name: "accepted_registrations", Entity: "accepted_registration", IDCol: "key",
		Cols: cols("repo_id key proposal_id accepted_status actor_id at:i org_id"),
		Key:  []string{"repo_id", "key"}, Times: []string{"at"},
	},
	{
		Name: "alignment_marks", Entity: "alignment_mark", IDCol: "item_key",
		Cols: cols("repo_id item_key reason evidence_hash actor_kind actor_id at:i revoked_at:i org_id"),
		Key:  []string{"repo_id", "item_key"}, Times: []string{"at", "revoked_at"},
	},
}

// PortableTables returns the human-judgment tables in export order.
func PortableTables() []*PortableTable { return slices.Clone(portable) }

// PortableTableNamed returns the table, or nil when it is not portable.
func PortableTableNamed(name string) *PortableTable {
	i := slices.IndexFunc(portable, func(t *PortableTable) bool { return t.Name == name })
	if i < 0 {
		return nil
	}
	return portable[i]
}

// PortableRow is one row: column name to value, which is a string, an int64, a []byte or nil (NULL).
type PortableRow map[string]any

// PortableRepo is the repository a row belongs to, as the exporting Mac knew it.
type PortableRepo struct {
	ID       string
	RootPath string
	Locator  []byte
}

func (t *PortableTable) colNames() []string {
	out := make([]string, len(t.Cols))
	for i, c := range t.Cols {
		out[i] = c.Name
	}
	return out
}

func (t *PortableTable) scan(rs interface{ Scan(...any) error }, extra ...any) (PortableRow, error) {
	vals := make([]any, len(t.Cols))
	ptrs := make([]any, 0, len(t.Cols)+len(extra))
	ptrs = append(ptrs, extra...)
	for i := range vals {
		ptrs = append(ptrs, &vals[i])
	}
	if err := rs.Scan(ptrs...); err != nil {
		return nil, err
	}
	out := make(PortableRow, len(t.Cols))
	for i, c := range t.Cols {
		v := vals[i]
		if b, ok := v.([]byte); ok && c.Type != ColBlob {
			v = string(b)
		}
		if s, ok := v.(string); ok && c.Type == ColBlob {
			v = []byte(s)
		}
		out[c.Name] = v
	}
	return out, nil
}

// ExportPortable calls fn with every judgment row of every repository the ledger knows (registered or removed),
// table by table in PortableTables order and in insertion order within a table, from one consistent read.
// Rows of a repository the ledger has no record of are skipped.
func (l *Ledger) ExportPortable(ctx context.Context, fn func(t *PortableTable, r *PortableRepo, row PortableRow) error) error {
	tx, err := l.db.Readers().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("ledger: export: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	repos := map[string]*PortableRepo{}
	rs, err := tx.QueryContext(ctx, `SELECT id, root_path, locator FROM repositories
		UNION ALL SELECT id, root_path, locator FROM removed_repositories`)
	if err != nil {
		return fmt.Errorf("ledger: export: %w", err)
	}
	for rs.Next() {
		var r PortableRepo
		if err := rs.Scan(&r.ID, &r.RootPath, &r.Locator); err != nil {
			_ = rs.Close()
			return fmt.Errorf("ledger: export: %w", err)
		}
		if _, dup := repos[r.ID]; !dup {
			repos[r.ID] = &r
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return fmt.Errorf("ledger: export: %w", err)
	}
	for _, t := range portable {
		if err := exportTable(ctx, tx, t, repos, fn); err != nil {
			return fmt.Errorf("ledger: export %s: %w", t.Name, err)
		}
	}
	return nil
}

func exportTable(ctx context.Context, tx *sql.Tx, t *PortableTable, repos map[string]*PortableRepo,
	fn func(*PortableTable, *PortableRepo, PortableRow) error,
) error {
	repoExpr := cmpOr(t.repoExpr, "repo_id")
	q := `SELECT ` + repoExpr + `, ` + strings.Join(t.colNames(), ", ") + ` FROM ` + t.Name
	if t.where != "" {
		q += ` WHERE ` + t.where
	}
	rs, err := tx.QueryContext(ctx, q+` ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer func() { _ = rs.Close() }()
	for rs.Next() {
		var repoID sql.NullString
		row, err := t.scan(rs, &repoID)
		if err != nil {
			return err
		}
		r, ok := repos[repoID.String]
		if !ok {
			continue
		}
		if err := fn(t, r, row); err != nil {
			return err
		}
	}
	return rs.Err()
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// PortableTx is the unit ledger.import writes in.
type PortableTx interface {
	// Get returns the stored row with r's key (every column for a table without a key), or nil.
	Get(t *PortableTable, r PortableRow) (PortableRow, error)
	// Put inserts r, or replaces the stored row with its key, and appends its change-feed row under org.
	Put(t *PortableTable, org actor.OrgID, r PortableRow) error
}

// errDryRun rolls a dry-run import back.
var errDryRun = errors.New("ledger: dry run")

// ImportPortable runs fn in one ledger unit as who. With dryRun the unit is rolled back after fn returns, so
// nothing is written whatever fn did. Foreign keys between imported rows (a verification superseded by a later
// one) are checked when fn returns, so fn may write the rows in file order.
func (l *Ledger) ImportPortable(ctx context.Context, who actor.Actor, dryRun bool, fn func(PortableTx) error) error {
	if who.Org == "" || who.Subject == "" || !who.Kind.Valid() {
		return fmt.Errorf("ledger: import needs an actor with org, subject and a valid kind, got %+v", who)
	}
	err := l.db.Update(ctx, func(tx *infra.Tx) error {
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		u := &portableUnit{tx: tx, who: who}
		defer func() { u.done = true }()
		if err := fn(u); err != nil {
			return err
		}
		if err := u.checkForeignKeys(); err != nil {
			return err
		}
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = OFF`); err != nil {
			return err
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		return nil
	}
	return err
}

type portableUnit struct {
	tx   *infra.Tx
	who  actor.Actor
	done bool
}

// checkForeignKeys fails when an imported row points at a row that is not there.
func (u *portableUnit) checkForeignKeys() error {
	for _, name := range []string{"verifications", "verification_dependencies"} {
		rs, err := u.tx.Query(`PRAGMA foreign_key_check(` + name + `)`)
		if err != nil {
			return err
		}
		bad := rs.Next()
		err = errors.Join(rs.Err(), rs.Close())
		if err != nil {
			return err
		}
		if bad {
			return fmt.Errorf("%w: a row of %s points at a verification that is not in the file", ErrPortableRow, name)
		}
	}
	return nil
}

// ErrPortableRow means a row does not fit the ledger (a missing required column, a value its checks refuse).
var ErrPortableRow = errors.New("ledger: row does not fit the ledger")

func (u *portableUnit) where(t *PortableTable, r PortableRow) (string, []any) {
	key := t.Key
	if key == nil {
		key = t.colNames()
	}
	parts := make([]string, len(key))
	args := make([]any, len(key))
	for i, c := range key {
		parts[i] = c + " IS ?"
		args[i] = r[c]
	}
	return strings.Join(parts, " AND "), args
}

func (u *portableUnit) Get(t *PortableTable, r PortableRow) (PortableRow, error) {
	if u.done {
		return nil, errUnitDone
	}
	w, args := u.where(t, r)
	row, err := t.scan(u.tx.QueryRow(`SELECT `+strings.Join(t.colNames(), ", ")+` FROM `+t.Name+` WHERE `+w+` LIMIT 1`, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

func (u *portableUnit) Put(t *PortableTable, org actor.OrgID, r PortableRow) error {
	if u.done {
		return errUnitDone
	}
	names := t.colNames()
	args := make([]any, len(names))
	for i, c := range names {
		args[i] = r[c]
	}
	q := `INSERT INTO ` + t.Name + `(` + strings.Join(names, ", ") + `) VALUES (` +
		strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", ") + `)`
	if t.Key != nil {
		set := make([]string, 0, len(names))
		for _, c := range names {
			if !slices.Contains(t.Key, c) {
				set = append(set, c+" = excluded."+c)
			}
		}
		q += ` ON CONFLICT(` + strings.Join(t.Key, ", ") + `) DO UPDATE SET ` + strings.Join(set, ", ")
	}
	if _, err := u.tx.Exec(q, args...); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrPortableRow, t.Name, err)
	}
	if t.Entity == "" {
		return nil
	}
	repoID, _ := r["repo_id"].(string)
	return u.tx.Emit(store.Change{
		OrgID: string(org), RepoID: repoID, EntityKind: t.Entity, EntityID: fmt.Sprint(r[t.IDCol]), Op: store.OpUpsert,
		ActorID: string(u.who.Subject),
	})
}
