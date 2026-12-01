// Package expect gives M3b's checks typed access to a fixture profile's
// expectations.json and to the ledger-seed files of fixtures/entropy-small.
//
// Only the fields M3b reads are typed; every other field is ignored (json/v2
// ignores unknown members by default). Free-form per-row "details" stay raw so
// a check decodes just what it needs. Files are found through testsupport (one
// locator for the module): a missing fixture skips the test, or fails it with
// PLUMB_REQUIRE_FIXTURES=1.
package expect

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// Expectations is the typed view of one expectations.json.
type Expectations struct {
	AsOf             string     `json:"as_of"`
	ExpectedAliases  []Alias    `json:"expected_aliases"`
	ExpectedDocs     []Doc      `json:"expected_docs"`
	ExpectedClusters []Cluster  `json:"expected_clusters"`
	ExpectedCounts   []Count    `json:"expected_counts"`
	ExpectedFindings []Finding  `json:"expected_findings"`
	Negative         []Negative `json:"negative"`
}

// Alias is an expected doc-id alias (for example after an unshallow).
type Alias struct {
	Scenario  string         `json:"scenario"`
	Repo      string         `json:"repo"`
	FromID    string         `json:"from_id"`
	Method    string         `json:"method"`
	Reason    string         `json:"reason"`
	Judgments int            `json:"judgments"`
	Details   jsontext.Value `json:"details"`
}

// Doc is an expected document row.
type Doc struct {
	Scenario string         `json:"scenario"`
	Repo     string         `json:"repo"`
	Key      string         `json:"key"`
	Path     string         `json:"path"`
	Details  jsontext.Value `json:"details"`
}

// Cluster is an expected document cluster (for example a version family).
type Cluster struct {
	Scenario  string         `json:"scenario"`
	Repo      string         `json:"repo"`
	Kind      string         `json:"kind"`
	Canonical string         `json:"canonical"`
	Members   []string       `json:"members"`
	Details   jsontext.Value `json:"details"`
}

// Count is an expected metric value.
type Count struct {
	Scenario string `json:"scenario"`
	Repo     string `json:"repo"`
	Metric   string `json:"metric"`
	Value    int    `json:"value"`
}

// Finding is an expected finding. Needle, Snapshot and ByteOffset are set only on
// some rows (ByteOffset is nil otherwise).
type Finding struct {
	Scenario     string         `json:"scenario"`
	Repo         string         `json:"repo"`
	Rule         string         `json:"rule"`
	Path         string         `json:"path"`
	Line         int            `json:"line"`
	ByteOffset   *int           `json:"byte_offset"`
	Severity     string         `json:"severity"`
	Basis        string         `json:"basis"`
	DefaultState string         `json:"default_state"`
	Needle       string         `json:"needle"`
	Snapshot     string         `json:"snapshot"`
	Details      jsontext.Value `json:"details"`
}

// Negative is a rule that must NOT fire on the given scenario (and path, if set).
type Negative struct {
	Scenario string `json:"scenario"`
	Repo     string `json:"repo"`
	Rule     string `json:"rule"`
	Path     string `json:"path"`
	Note     string `json:"note"`
}

// Load reads and parses fixtures/entropy-<profile>/expectations.json.
func Load(t testing.TB, profile string) *Expectations {
	t.Helper()
	return parse(t, fixtree.Expectations(t, profile), profile)
}

func parse(t testing.TB, data []byte, profile string) *Expectations {
	t.Helper()
	var e Expectations
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatalf("parse expectations.json of %s: %v", profile, err)
	}
	return &e
}

// SeedPath returns the path of fixtures/entropy-small/ledger-seed/<scenario>.json.
func SeedPath(t testing.TB, scenario string) string {
	t.Helper()
	return testsupport.Fixture(t, "small", "ledger-seed/"+scenario+".json")
}

// Match is a filter: an empty field matches everything.
type Match struct {
	Scenario string
	Repo     string
	Kind     string // clusters only
}

func (m Match) ok(scenario, repo string) bool {
	return (m.Scenario == "" || m.Scenario == scenario) && (m.Repo == "" || m.Repo == repo)
}

// Aliases returns the alias rows matching m (Kind is ignored).
func (e *Expectations) Aliases(m Match) []Alias {
	return filter(e.ExpectedAliases, m, func(r Alias) (string, string) { return r.Scenario, r.Repo })
}

// Docs returns the doc rows matching m (Kind is ignored).
func (e *Expectations) Docs(m Match) []Doc {
	return filter(e.ExpectedDocs, m, func(r Doc) (string, string) { return r.Scenario, r.Repo })
}

// Counts returns the count rows matching m (Kind is ignored).
func (e *Expectations) Counts(m Match) []Count {
	return filter(e.ExpectedCounts, m, func(r Count) (string, string) { return r.Scenario, r.Repo })
}

// Findings returns the finding rows matching m (Kind is ignored).
func (e *Expectations) Findings(m Match) []Finding {
	return filter(e.ExpectedFindings, m, func(r Finding) (string, string) { return r.Scenario, r.Repo })
}

// Negatives returns the negative rows matching m (Kind is ignored).
func (e *Expectations) Negatives(m Match) []Negative {
	return filter(e.Negative, m, func(r Negative) (string, string) { return r.Scenario, r.Repo })
}

// Clusters returns the cluster rows matching m, including Kind.
func (e *Expectations) Clusters(m Match) []Cluster {
	rows := filter(e.ExpectedClusters, m, func(r Cluster) (string, string) { return r.Scenario, r.Repo })
	if m.Kind == "" {
		return rows
	}
	out := rows[:0:0]
	for _, r := range rows {
		if r.Kind == m.Kind {
			out = append(out, r)
		}
	}
	return out
}

func filter[R any](rows []R, m Match, key func(R) (string, string)) []R {
	var out []R
	for _, r := range rows {
		if s, repo := key(r); m.ok(s, repo) {
			out = append(out, r)
		}
	}
	return out
}
