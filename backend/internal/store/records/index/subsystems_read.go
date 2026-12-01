package index

import (
	"context"
	"database/sql"
	"encoding/json/v2"

	"plumb.app/backend/internal/store"
)

const (
	listSubsystems = "subsystems"
	listMembers    = "entity_members"
)

const subsystemColumns = `key, title, title_basis, kind, status, root_paths, manifest_path, parent_key, source_files,
	source_lines, coverage, canonical_doc_id, derivation`

type rowScanner interface{ Scan(dest ...any) error }

func scanSubsystem(r rowScanner) (store.SubsystemRecord, error) {
	var (
		s                           store.SubsystemRecord
		roots, deriv                string
		manifest, parent, canonical sql.NullString
	)
	if err := r.Scan(&s.Key, &s.Title, &s.TitleBasis, &s.Kind, &s.Status, &roots, &manifest, &parent, &s.SourceFiles,
		&s.SourceLines, &s.Coverage, &canonical, &deriv); err != nil {
		return s, err
	}
	var d derivationJSON
	if err := json.Unmarshal([]byte(roots), &s.RootPaths); err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(deriv), &d); err != nil {
		return s, err
	}
	s.ManifestPath, s.ParentKey, s.CanonicalDoc = manifest.String, parent.String, canonical.String
	s.Derivation = store.Derivation{Rule: d.Rule, Reasons: d.Reasons}
	return s, nil
}

// Subsystems implements store.SubsystemReader.
func (s *Subsystems) Subsystems(ctx context.Context, key store.SnapshotKey, p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listSubsystems, 1)
	if err != nil {
		return nil, "", err
	}
	snap, err := readSnapshotID(ctx, s.db.Readers(), s.repo, key)
	if err != nil {
		return nil, "", err
	}
	q := `SELECT ` + subsystemColumns + ` FROM subsystems WHERE snapshot_id = ?`
	args := []any{snap}
	if after != nil {
		q += ` AND key > ?`
		args = append(args, after[0])
	}
	q += ` ORDER BY key LIMIT ?`
	return pageOn(ctx, s.db.Readers(), p, q, args, func(r *sql.Rows) (store.SubsystemRecord, []string, error) {
		rec, err := scanSubsystem(r)
		return rec, []string{rec.Key}, err
	}, func(last []string) store.Cursor { return encodeCursor(listSubsystems, last...) })
}

// Members implements store.SubsystemReader.
func (s *Subsystems) Members(ctx context.Context, key store.SnapshotKey, owner store.OwnerRef, p store.Page) ([]store.MemberRecord, store.Cursor, error) {
	after, err := decodeCursor(p.Cursor, listMembers, 2)
	if err != nil {
		return nil, "", err
	}
	snap, err := readSnapshotID(ctx, s.db.Readers(), s.repo, key)
	if err != nil {
		return nil, "", err
	}
	var idQuery string
	switch owner.Kind {
	case store.OwnerSubsystem:
		idQuery = `SELECT id FROM subsystems WHERE snapshot_id = ? AND key = ?`
	case store.OwnerTopicCluster:
		idQuery = `SELECT id FROM topic_clusters WHERE snapshot_id = ? AND cluster_key = ?`
	default:
		return nil, "", notFound("owner kind " + string(owner.Kind))
	}
	var ownerID int64
	if err := s.db.Readers().QueryRowContext(ctx, idQuery, snap, owner.Key).Scan(&ownerID); err != nil {
		return nil, "", notFoundOr(err, string(owner.Kind)+" "+owner.Key)
	}
	q := `SELECT member_kind, member_id, weight, tier, reason FROM entity_members
		WHERE snapshot_id = ? AND owner_kind = ? AND owner_id = ?`
	args := []any{snap, string(owner.Kind), ownerID}
	if after != nil {
		q += ` AND (member_kind, member_id) > (?, ?)`
		args = append(args, after[0], after[1])
	}
	q += ` ORDER BY member_kind, member_id LIMIT ?`
	return pageOn(ctx, s.db.Readers(), p, q, args, func(r *sql.Rows) (store.MemberRecord, []string, error) {
		m := store.MemberRecord{Owner: owner}
		err := r.Scan(&m.MemberKind, &m.MemberID, &m.Weight, &m.Tier, &m.Reason)
		return m, []string{m.MemberKind, m.MemberID}, err
	}, func(last []string) store.Cursor { return encodeCursor(listMembers, last...) })
}

// SubsystemOf implements store.SubsystemReader.
func (s *Subsystems) SubsystemOf(ctx context.Context, key store.SnapshotKey, path string) (store.SubsystemRecord, bool, error) {
	snap, err := readSnapshotID(ctx, s.db.Readers(), s.repo, key)
	if err != nil {
		return store.SubsystemRecord{}, false, err
	}
	if path == "" {
		return store.SubsystemRecord{}, false, nil
	}
	// A root contains the path when it is the path or a prefix ending on a "/" boundary; the longest root wins.
	row := s.db.Readers().QueryRowContext(ctx, `SELECT `+subsystemColumns+` FROM subsystems
		WHERE snapshot_id = ?1 AND status <> 'removed' AND EXISTS (SELECT 1 FROM json_each(root_paths) r
			WHERE r.value = ?2 OR substr(?2, 1, length(r.value) + 1) = r.value || '/')
		ORDER BY (SELECT max(length(r.value)) FROM json_each(root_paths) r
			WHERE r.value = ?2 OR substr(?2, 1, length(r.value) + 1) = r.value || '/') DESC, key LIMIT 1`, snap, path)
	rec, err := scanSubsystem(row)
	if err == sql.ErrNoRows {
		return store.SubsystemRecord{}, false, nil
	}
	return rec, err == nil, err
}
