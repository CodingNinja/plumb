package main

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"
)

// defaultAuthority is the authority Plumb gives a document nobody scored (backend/internal/store/scores.go).
const defaultAuthority = 50

// candidate is one document of a system that could be its source of truth.
type candidate struct {
	docID, path, intent, lifecycle, label, validity, title, paragraph string
	tier                                                              string
	weight                                                            float64
	authority                                                         int
	clusterCanonical, contested                                       bool
}

type system struct {
	id           int64
	key, title   string
	folders      string
	canonicalDoc string
	members      []*candidate
}

func tierRank(t string) int {
	switch t {
	case "direct":
		return 0
	case "structural":
		return 1
	}
	return 2
}

// trusted mirrors service/lists systemfacts.go: a document that is not old, a proposal or notes, and whose evidence
// has not broken, may be a source of truth.
func (c *candidate) trusted() bool {
	switch {
	case c.lifecycle == "superseded", c.lifecycle == "archived", c.lifecycle == "historical":
		return false
	case strings.Contains(c.intent, "proposal"), c.intent == "investigation", c.intent == "session_notes":
		return false
	}
	return c.validity != "evidence_broken"
}

// pick repeats how Plumb chooses a system's source of truth (service/lists systemfacts.go, sourceOf): the best
// scored canonical document of a topic cluster among the members (or the system's own canonical document), else the
// best trusted member at or above the default authority. It returns the pick, how it was picked, and the best
// authority among the other documents that could have been picked.
func pick(sys *system) (best *candidate, how string, runnerUp int) {
	var pool []*candidate
	for _, m := range sys.members {
		if m.docID == sys.canonicalDoc {
			pool = append([]*candidate{m}, pool...)
		} else if m.clusterCanonical {
			pool = append(pool, m)
		}
	}
	how = "canonical document of a group of similar documents"
	if len(pool) == 0 {
		how = "most authoritative trusted document"
		for _, m := range sys.members {
			if m.trusted() && m.authority >= defaultAuthority {
				pool = append(pool, m)
			}
		}
	}
	for _, m := range pool {
		if best == nil || m.authority > best.authority {
			best = m
		}
	}
	for _, m := range pool {
		if m != best && m.authority > runnerUp {
			runnerUp = m.authority
		}
	}
	return best, how, runnerUp
}

func loadSystems(d *sql.DB, snap int64) ([]*system, error) {
	rs, err := d.Query(`SELECT id, key, title, root_paths, COALESCE(canonical_doc_id, '') FROM subsystems WHERE snapshot_id = ?1 ORDER BY key`, snap)
	if err != nil {
		return nil, err
	}
	var out []*system
	byID := map[int64]*system{}
	for rs.Next() {
		s := &system{}
		if err := rs.Scan(&s.id, &s.key, &s.title, &s.folders, &s.canonicalDoc); err != nil {
			rs.Close()
			return nil, err
		}
		out = append(out, s)
		byID[s.id] = s
	}
	rs.Close()
	canon := map[string]bool{}
	contested := map[string]bool{}
	cs, err := d.Query(`SELECT tc.canonical_doc_id, tc.is_contested FROM topic_cluster_members m JOIN topic_clusters tc ON tc.id = m.cluster_id
		WHERE tc.snapshot_id = ?1 AND tc.canonical_doc_id = m.doc_id`, snap)
	if err != nil {
		return nil, err
	}
	for cs.Next() {
		var id string
		var c int
		if err := cs.Scan(&id, &c); err != nil {
			cs.Close()
			return nil, err
		}
		canon[id] = true
		contested[id] = contested[id] || c == 1
	}
	cs.Close()
	ms, err := d.Query(`SELECT em.owner_id, sd.doc_id, sd.path, sd.intent, sd.lifecycle_base, COALESCE(sd.authority_label, ''),
		COALESCE(ds.validity, ''), COALESCE(c.title, ''), COALESCE(c.first_paragraph, ''), em.tier, em.weight, COALESCE(ds.authority, ?2)
		FROM entity_members em JOIN snapshot_documents sd ON sd.snapshot_id = em.snapshot_id AND sd.doc_id = em.member_id
		JOIN contents c ON c.id = sd.content_id
		LEFT JOIN doc_scores ds ON ds.snapshot_id = sd.snapshot_id AND ds.doc_id = sd.doc_id
		WHERE em.snapshot_id = ?1 AND em.owner_kind = 'subsystem' AND em.member_kind = 'doc'`, snap, defaultAuthority)
	if err != nil {
		return nil, err
	}
	defer ms.Close()
	for ms.Next() {
		var owner int64
		c := &candidate{}
		if err := ms.Scan(&owner, &c.docID, &c.path, &c.intent, &c.lifecycle, &c.label, &c.validity, &c.title, &c.paragraph,
			&c.tier, &c.weight, &c.authority); err != nil {
			return nil, err
		}
		c.clusterCanonical, c.contested = canon[c.docID], contested[c.docID]
		if s := byID[owner]; s != nil {
			s.members = append(s.members, c)
		}
	}
	for _, s := range out {
		sort.SliceStable(s.members, func(i, j int) bool {
			a, b := s.members[i], s.members[j]
			if tierRank(a.tier) != tierRank(b.tier) {
				return tierRank(a.tier) < tierRank(b.tier)
			}
			if a.weight != b.weight {
				return a.weight > b.weight
			}
			return a.path < b.path
		})
	}
	return out, ms.Err()
}

// sourceRows lists each system's source of truth, or (summary) the sentence Plumb quotes from it.
func sourceRows(d *sql.DB, snap int64, summary bool) ([]Row, error) {
	systems, err := loadSystems(d, snap)
	if err != nil {
		return nil, err
	}
	var out []Row
	for _, s := range systems {
		best, how, runnerUp := pick(s)
		if best == nil {
			continue
		}
		score, margin := float64(best.authority), float64(best.authority-runnerUp)
		r := Row{Subject: s.key, SubjectPath: best.path, Inputs: map[string]any{
			"system_title": s.title, "system_folders": s.folders, "document_kind": best.intent, "document_title": best.title,
			"authority_label": best.label, "lifecycle": best.lifecycle, "how_picked": how, "members_considered": len(s.members),
		}}
		var folders []string
		_ = json.Unmarshal([]byte(s.folders), &folders)
		under := false
		for _, f := range folders {
			f = strings.TrimSuffix(f, "/")
			if f == "" || f == "." || strings.HasPrefix(best.path, f+"/") {
				under = true
			}
		}
		r.Inputs["document_under_system_folder"] = under
		r.Inputs["document_path_names_system"] = strings.Contains(strings.ToLower(best.path), strings.ToLower(s.key))
		if best.contested {
			r.Inputs["document_has_a_competing_twin"] = true
		}
		if summary {
			r.Kind = "system_summary"
			r.AttributedTo = firstSentence(best.paragraph)
			if r.AttributedTo == "" {
				continue
			}
			r.Inputs["paragraph"] = best.paragraph
			r.Inputs["describes_the_document_not_the_system"] = descriptive.MatchString(best.paragraph)
		} else {
			r.Kind = "system_source_of_truth"
			r.AttributedTo = best.path
			r.Score, r.Margin = &score, &margin
		}
		out = append(out, r)
	}
	return out, nil
}

// firstSentence is the quoted sentence Plumb shows (service/lists systems_graph.go).
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i+1 < len(s); i++ {
		if (s[i] == '.' || s[i] == '!' || s[i] == '?') && s[i+1] == ' ' {
			s = s[:i+1]
			break
		}
	}
	if utf8.RuneCountInString(s) > 200 {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:199])) + "…"
	}
	return s
}
