package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The feed entity kinds of the subsystem store (S4): one row per replace, with the snapshot's entity id.
const (
	EntitySubsystems   = "subsystems"
	EntityTopicMembers = "topic_members"
)

// Subsystems is the SQLite implementation of store.SubsystemStore for one repository's index (tables subsystems and
// entity_members, §9.2).
type Subsystems struct {
	db   *infra.DB
	repo string
}

var _ store.SubsystemStore = (*Subsystems)(nil)

// NewSubsystems returns the subsystem store of repository repoID on db, which must be an opened index database with
// a writer lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewSubsystems(db *infra.DB, repoID string) (*Subsystems, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Subsystems{db: db, repo: repoID}, nil
}

type subsystemRecorder struct {
	steps []func(*unit) error
	err   error
}

var _ store.SubsystemTx = (*subsystemRecorder)(nil)

func (r *subsystemRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.SubsystemWriter.
func (s *Subsystems) Update(ctx context.Context, fn func(store.SubsystemTx) error) error {
	rec := &subsystemRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	return runSteps(ctx, s.db, s.repo, rec.steps)
}

func in(v string, allowed ...string) bool { return slices.Contains(allowed, v) }

// checkSubsystem reports why s cannot be stored.
func checkSubsystem(s *store.SubsystemRecord) error {
	label := "subsystem " + s.Key
	switch {
	case s.Key == "" || s.Title == "":
		return errors.New("index: a subsystem needs a key and a title")
	case !in(s.TitleBasis, store.TitleManifest, store.TitlePath, store.TitleHeading, store.TitleAIHypothesis, store.TitleUser):
		return fmt.Errorf("index: %s has unknown title basis %q", label, s.TitleBasis)
	case !in(s.Kind, store.SubsystemModule, store.SubsystemDirectory, store.SubsystemOther):
		return fmt.Errorf("index: %s has unknown kind %q", label, s.Kind)
	case !in(s.Status, store.SubsystemImplemented, store.SubsystemPlanned, store.SubsystemRemoved):
		return fmt.Errorf("index: %s has unknown status %q", label, s.Status)
	case !in(s.Coverage, store.CoverageDocumented, store.CoverageThin, store.CoverageMissing):
		return fmt.Errorf("index: %s has unknown coverage %q", label, s.Coverage)
	case len(s.RootPaths) == 0:
		return fmt.Errorf("index: %s has no root path", label)
	case s.SourceFiles < 0 || s.SourceLines < 0:
		return fmt.Errorf("index: %s has a negative size", label)
	}
	for _, p := range s.RootPaths {
		if p == "" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
			return fmt.Errorf("index: %s has root path %q: need a repo-relative path without a leading or trailing slash", label, p)
		}
	}
	return nil
}

func checkMember(m *store.MemberRecord, owner store.OwnerKind) error {
	label := fmt.Sprintf("member %s %q of %s", m.MemberKind, m.MemberID, m.Owner.Key)
	switch {
	case m.Owner.Kind != owner:
		return fmt.Errorf("index: %s has owner kind %q, want %q", label, m.Owner.Kind, owner)
	case m.Owner.Key == "" || m.MemberID == "":
		return errors.New("index: a member needs an owner key and a member id")
	case !in(m.MemberKind, store.MemberDoc, store.MemberFile, store.MemberSymbol, store.MemberDecision, store.MemberIdea,
		store.MemberTest, store.MemberAPIOp, store.MemberDirective):
		return fmt.Errorf("index: %s has unknown member kind", label)
	case math.IsNaN(m.Weight) || m.Weight < 0 || m.Weight > 1:
		return fmt.Errorf("index: %s has weight %v outside [0, 1]", label, m.Weight)
	case m.Tier == "":
		return fmt.Errorf("index: %s has no tier", label)
	}
	return nil
}

type entityMemberKey struct {
	owner store.OwnerRef
	kind  string
	id    string
}

func collectMembers(members iter.Seq[store.MemberRecord], owner store.OwnerKind) ([]store.MemberRecord, error) {
	var out []store.MemberRecord
	seen := map[entityMemberKey]bool{}
	for m := range members {
		if len(out) >= store.MaxSubsystemRows {
			return nil, fmt.Errorf("index: more than %d members", store.MaxSubsystemRows)
		}
		if err := checkMember(&m, owner); err != nil {
			return nil, err
		}
		k := entityMemberKey{m.Owner, m.MemberKind, m.MemberID}
		if seen[k] {
			return nil, fmt.Errorf("index: two members %s %q of %s", m.MemberKind, m.MemberID, m.Owner.Key)
		}
		seen[k] = true
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b store.MemberRecord) int {
		return cmpStrings(a.Owner.Key, b.Owner.Key, a.MemberKind, b.MemberKind, a.MemberID, b.MemberID)
	})
	return out, nil
}

// cmpStrings compares string pairs in order: (a1, b1), (a2, b2)...
func cmpStrings(pairs ...string) int {
	for i := 0; i+1 < len(pairs); i += 2 {
		if c := compareStr(pairs[i], pairs[i+1]); c != 0 {
			return c
		}
	}
	return 0
}

// ReplaceSubsystems implements store.SubsystemTx.
func (r *subsystemRecorder) ReplaceSubsystems(key store.SnapshotKey, subsystems iter.Seq[store.SubsystemRecord], members iter.Seq[store.MemberRecord]) error {
	if !key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", key.Kind))
	}
	r.steps = append(r.steps, func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		var subs []store.SubsystemRecord
		keys := map[string]bool{}
		for s := range subsystems {
			if len(subs) >= store.MaxSubsystemRows {
				return fmt.Errorf("index: more than %d subsystems", store.MaxSubsystemRows)
			}
			if err := checkSubsystem(&s); err != nil {
				return err
			}
			if keys[s.Key] {
				return fmt.Errorf("index: two subsystems with key %q", s.Key)
			}
			keys[s.Key] = true
			subs = append(subs, s)
		}
		slices.SortFunc(subs, func(a, b store.SubsystemRecord) int { return compareStr(a.Key, b.Key) })
		mem, err := collectMembers(members, store.OwnerSubsystem)
		if err != nil {
			return err
		}
		for i := range mem {
			if !keys[mem[i].Owner.Key] {
				return fmt.Errorf("index: member %q belongs to unknown subsystem %q", mem[i].MemberID, mem[i].Owner.Key)
			}
		}
		if err := u.exec(`DELETE FROM entity_members WHERE snapshot_id = ? AND owner_kind = 'subsystem'`, snap.id); err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM subsystems WHERE snapshot_id = ?`, snap.id); err != nil {
			return err
		}
		h := sha256.New()
		ids := map[string]int64{}
		for i := range subs {
			s := &subs[i]
			id, b, err := insertSubsystem(u, snap.id, s)
			if err != nil {
				return err
			}
			ids[s.Key] = id
			_, _ = fmt.Fprintf(h, "S %q %q %s\n", s.Key, s.Title, b)
		}
		if err := insertMembers(u, snap.id, mem, func(o store.OwnerRef) (int64, error) { return ids[o.Key], nil }, h); err != nil {
			return err
		}
		return emitSubsystemReplace(u, EntitySubsystems, key, snap.primary, len(subs)+len(mem), h)
	})
	return nil
}

func insertSubsystem(u *unit, snapID int64, s *store.SubsystemRecord) (int64, string, error) {
	roots, err := jsonList(s.RootPaths)
	if err != nil {
		return 0, "", err
	}
	reasons := s.Derivation.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	deriv, err := json.Marshal(derivationJSON{Rule: s.Derivation.Rule, Reasons: reasons})
	if err != nil {
		return 0, "", err
	}
	res, err := u.tx.Exec(`INSERT INTO subsystems(snapshot_id, key, title, title_basis, kind, status, root_paths,
			manifest_path, parent_key, source_files, source_lines, coverage, canonical_doc_id, derivation)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		snapID, s.Key, s.Title, s.TitleBasis, s.Kind, s.Status, roots, nullStr(s.ManifestPath), nullStr(s.ParentKey),
		s.SourceFiles, s.SourceLines, s.Coverage, nullStr(s.CanonicalDoc), string(deriv))
	if err != nil {
		return 0, "", err
	}
	id, err := res.LastInsertId()
	hashed := fmt.Sprintf("%s %q %q %q %q %q %q %d %d %q %s", roots, s.TitleBasis, s.Kind, s.Status, s.ManifestPath,
		s.ParentKey, s.CanonicalDoc, s.SourceFiles, s.SourceLines, s.Coverage, deriv)
	return id, hashed, err
}

type derivationJSON struct {
	Rule    string   `json:"rule"`
	Reasons []string `json:"reasons"`
}

func insertMembers(u *unit, snapID int64, mem []store.MemberRecord, owner func(store.OwnerRef) (int64, error), h interface{ Write([]byte) (int, error) }) error {
	for i := range mem {
		m := &mem[i]
		id, err := owner(m.Owner)
		if err != nil {
			return err
		}
		if err := u.exec(`INSERT INTO entity_members(snapshot_id, owner_kind, owner_id, member_kind, member_id, weight, tier, reason)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, snapID, string(m.Owner.Kind), id, m.MemberKind, m.MemberID, m.Weight, m.Tier, m.Reason); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(h, "M %q %q %q %v %q %q\n", m.Owner.Key, m.MemberKind, m.MemberID, m.Weight, m.Tier, m.Reason)
	}
	return nil
}

func emitSubsystemReplace(u *unit, kind string, key store.SnapshotKey, primary bool, rows int, h interface{ Sum([]byte) []byte }) error {
	op := store.OpUpsert
	if rows == 0 {
		op = store.OpDelete
	}
	return u.emit(kind, entityID(key), feedView(key, primary), op, hex.EncodeToString(h.Sum(nil)))
}

// ReplaceTopicMembers implements store.SubsystemTx.
func (r *subsystemRecorder) ReplaceTopicMembers(key store.SnapshotKey, members iter.Seq[store.MemberRecord]) error {
	if !key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", key.Kind))
	}
	r.steps = append(r.steps, func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		mem, err := collectMembers(members, store.OwnerTopicCluster)
		if err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM entity_members WHERE snapshot_id = ? AND owner_kind = 'topic_cluster'`, snap.id); err != nil {
			return err
		}
		h := sha256.New()
		err = insertMembers(u, snap.id, mem, func(o store.OwnerRef) (int64, error) {
			var id int64
			err := u.tx.QueryRow(`SELECT id FROM topic_clusters WHERE snapshot_id = ? AND cluster_key = ?`, snap.id, o.Key).Scan(&id)
			return id, notFoundOr(err, "topic cluster "+o.Key)
		}, h)
		if err != nil {
			return err
		}
		return emitSubsystemReplace(u, EntityTopicMembers, key, snap.primary, len(mem), h)
	})
	return nil
}
