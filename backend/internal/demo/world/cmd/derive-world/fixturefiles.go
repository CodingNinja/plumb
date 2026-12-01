package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

// expFile is the part of fixtures/entropy-small/expectations.json the world uses.
type expFile struct {
	Seed             int64         `json:"seed"`
	Profile          string        `json:"profile"`
	GeneratorVersion int           `json:"generator_version"`
	Findings         []*expFinding `json:"expected_findings"`
	Clusters         []expCluster  `json:"expected_clusters"`
	Decisions        []expDec      `json:"expected_decisions"`
	Counts           []expCount    `json:"expected_counts"`
	Alignment        []*expFinding `json:"expected_alignment"`
}

type expFinding struct {
	Scenario     string         `json:"scenario"`
	Rule         string         `json:"rule"`
	Repo         string         `json:"repo"`
	Path         string         `json:"path"`
	Line         int            `json:"line"`
	Severity     string         `json:"severity"`
	Basis        string         `json:"basis"`
	DefaultState string         `json:"default_state"`
	Details      map[string]any `json:"details"`
}

type expCluster struct {
	Kind      string         `json:"kind"`
	Repo      string         `json:"repo"`
	Members   []string       `json:"members"`
	Canonical string         `json:"canonical"`
	Details   map[string]any `json:"details"`
}

type expDec struct {
	Key     string         `json:"key"`
	Path    string         `json:"path"`
	Repo    string         `json:"repo"`
	Details map[string]any `json:"details"`
}

type expCount struct {
	Scenario string `json:"scenario"`
	Metric   string `json:"metric"`
	Value    int    `json:"value"`
}

// seedFile is one fixtures/entropy-small/ledger-seed/<scenario>.json.
type seedFile struct {
	Scenario      string       `json:"scenario"`
	DocAnchors    []seedAnchor `json:"doc_anchors"`
	DocOverrides  []*seedRow   `json:"doc_overrides"`
	FindingStates []*seedRow   `json:"finding_states"`
	Refutations   []*seedRow   `json:"refutations"`
	Verifications []*seedRow   `json:"verifications"`
	Dependencies  []seedDepRow `json:"verification_dependencies"`
}

type seedAnchor struct {
	DocID string `json:"doc_id"`
	Path  string `json:"path"`
}

type seedRow struct {
	ID             string `json:"id"`
	DocID          string `json:"doc_id"`
	SourceDocID    string `json:"source_doc_id"`
	At             int64  `json:"at"`
	ActorID        string `json:"actor_id"`
	ActorKind      string `json:"actor_kind"`
	State          string `json:"state"`
	Reason         string `json:"reason"`
	Note           string `json:"note"`
	Method         string `json:"method"`
	Basis          string `json:"basis"`
	Attested       int    `json:"attested"`
	VerifiedCommit string `json:"verified_commit_oid"`
	Pin            string `json:"authority_pin"`
	Subject        string `json:"subject_text"`
	Predicate      string `json:"predicate_text"`
	Object         string `json:"object_text"`
	Correct        string `json:"correct_statement"`
}

type seedDepRow struct {
	Verification string `json:"verification_id"`
	Path         string `json:"path"`
	Literal      string `json:"literal"`
	Kind         string `json:"dep_kind"`
	Tier         string `json:"tier"`
}

// fixtureFiles is everything read from the fixture directory besides the git repositories.
type fixtureFiles struct {
	exp        expFile
	seeds      []seedFile
	transcript []transcriptRow
}

type transcriptRow struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Session   string `json:"sessionId"`
	Branch    string `json:"gitBranch"`
	Message   struct {
		Model   string         `json:"model"`
		Content jsontext.Value `json:"content"`
	} `json:"message"`
}

func readFixtureFiles(fixtures *os.Root) (*fixtureFiles, error) {
	f := &fixtureFiles{}
	b, err := fixtures.ReadFile("expectations.json")
	if err != nil {
		return nil, fmt.Errorf("expectations.json: %w", err)
	}
	if err := json.Unmarshal(b, &f.exp); err != nil {
		return nil, fmt.Errorf("expectations.json: %w", err)
	}
	entries, err := readDirNames(fixtures, "ledger-seed")
	if err != nil {
		return nil, err
	}
	for _, name := range entries {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		b, err := fixtures.ReadFile(path.Join("ledger-seed", name))
		if err != nil {
			return nil, err
		}
		var s seedFile
		if err := json.Unmarshal(b, &s); err != nil {
			return nil, fmt.Errorf("ledger-seed/%s: %w", name, err)
		}
		f.seeds = append(f.seeds, s)
	}
	sort.Slice(f.seeds, func(i, j int) bool { return f.seeds[i].Scenario < f.seeds[j].Scenario })
	tb, err := fixtures.ReadFile("transcripts/transcriptBeliefTrace.jsonl")
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(tb)), "\n") {
		var r transcriptRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("transcript row: %w", err)
		}
		f.transcript = append(f.transcript, r)
	}
	return f, nil
}

func readDirNames(root *os.Root, dir string) ([]string, error) {
	d, err := root.Open(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = d.Close() }()
	ents, err := d.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

func epoch(sec int64) time.Time { return time.Unix(sec, 0).UTC() }
