// Package annotations is the shared annotations file, .plumb/annotations.json (APP_DESIGN §9.5): the human
// judgments of one repository written into the repository itself, so they travel with it (another Mac, a
// colleague, CI). Build turns the ledger into the file, Encode writes it in its one canonical form (sorted keys,
// stable order, one entry per line), Parse reads it back, and Overlay adds what it holds to the ledger rows L2
// derives from, the ledger winning on conflict.
//
// The file is written only by the explicit annotations.export op after a preview (consent share_annotations);
// nothing here writes on its own.
package annotations

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Path is the file's repository-relative path.
const Path = ".plumb/annotations.json"

// Version is the format version Build writes and Parse reads.
const Version = 1

// File is the shared annotations file. Every entry names its document by doc_uid (what judgments attach to) and
// by its current path (for the person reading the file or its diff).
type File struct {
	Version       int            `json:"version"`
	GeneratedBy   string         `json:"generated_by"`
	FindingStates []FindingState `json:"finding_states"`
	Suppressions  []Suppression  `json:"suppressions"`
	DocOverrides  []DocOverride  `json:"doc_overrides"`
	Verifications []Verification `json:"verifications"`
	Tripwires     []Tripwire     `json:"tripwires"`
	Refutations   []Refutation   `json:"refutations"`
}

// FindingState is a person's judgment of one finding. Rule, Doc and DocUID are labels (what the finding is about);
// the fingerprint is the key.
type FindingState struct {
	Fingerprint    string `json:"fingerprint"`
	Rule           string `json:"rule,omitzero"`
	Doc            string `json:"doc,omitzero"`
	DocUID         string `json:"doc_uid,omitzero"`
	State          string `json:"state"`
	Reason         string `json:"reason,omitzero"`
	EvidenceHash   string `json:"evidence_hash"`
	ReopenOnChange bool   `json:"reopen_on_change,omitzero"`
	At             string `json:"at,omitzero"`
}

// Suppression is a scope rule: "intentional for docs like this".
type Suppression struct {
	Rule      string `json:"rule,omitzero"`
	Category  string `json:"category,omitzero"`
	Doc       string `json:"doc,omitzero"`
	DocUID    string `json:"doc_uid,omitzero"`
	PathGlob  string `json:"path_glob,omitzero"`
	Intent    string `json:"intent,omitzero"`
	Reason    string `json:"reason"`
	At        string `json:"at,omitzero"`
	ExpiresAt string `json:"expires_at,omitzero"`
}

// DocOverride is a person's annotation of one document: kept classification, authority, lifecycle, supersession.
type DocOverride struct {
	Doc                string `json:"doc,omitzero"`
	DocUID             string `json:"doc_uid"`
	Intent             string `json:"intent,omitzero"`
	Lifecycle          string `json:"lifecycle,omitzero"`
	AuthorityPin       string `json:"authority_pin,omitzero"`
	SupersedesDocUID   string `json:"supersedes_doc_uid,omitzero"`
	SupersededByDocUID string `json:"superseded_by_doc_uid,omitzero"`
	Note               string `json:"note,omitzero"`
	At                 string `json:"at,omitzero"`
}

// Verification is a person's "this document is still true", with the lockfile it was verified against.
type Verification struct {
	Doc             string          `json:"doc,omitzero"`
	DocUID          string          `json:"doc_uid"`
	ClaimKey        string          `json:"claim_key,omitzero"`
	SectionAnchor   string          `json:"section_anchor,omitzero"`
	DocContentOID   string          `json:"doc_content_oid"`
	WorktreeDirty   bool            `json:"worktree_dirty,omitzero"`
	Note            string          `json:"note,omitzero"`
	VerifiedAgainst VerifiedAgainst `json:"verified_against"`
}

// VerifiedAgainst is what a verification was made against.
type VerifiedAgainst struct {
	Commit       string       `json:"commit"`
	At           string       `json:"at,omitzero"`
	By           string       `json:"by"`
	Dependencies []Dependency `json:"dependencies,omitzero"`
}

// Dependency is one lockfile entry of a verification, in its ordinal order.
type Dependency struct {
	Kind      string `json:"kind"`
	Path      string `json:"path,omitzero"`
	Key       string `json:"key,omitzero"`
	Literal   string `json:"literal,omitzero"`
	Fact      string `json:"fact,omitzero"`
	Hash      string `json:"hash,omitzero"`
	Signature string `json:"signature,omitzero"`
	Body      string `json:"body,omitzero"`
	Value     string `json:"value,omitzero"`
	Tier      string `json:"tier"`
}

// Tripwire is a decision watch: a pattern that, once it appears, says a decision may be broken.
type Tripwire struct {
	Decision string `json:"decision"`
	Kind     string `json:"kind"`
	Pattern  string `json:"pattern"`
	Enabled  bool   `json:"enabled"`
	At       string `json:"at,omitzero"`
}

// Refutation is a statement a person said is wrong.
type Refutation struct {
	Subject          string `json:"subject"`
	Predicate        string `json:"predicate"`
	Object           string `json:"object"`
	PatternKey       string `json:"pattern_key,omitzero"`
	Reason           string `json:"reason"`
	CorrectStatement string `json:"correct_statement,omitzero"`
	Origin           string `json:"origin,omitzero"`
	At               string `json:"at,omitzero"`
}

// Entries is the number of judgments f holds, all kinds together.
func (f *File) Entries() int {
	return len(f.FindingStates) + len(f.Suppressions) + len(f.DocOverrides) + len(f.Verifications) +
		len(f.Tripwires) + len(f.Refutations)
}

// atLayout is how times are written: UTC, milliseconds only when not zero.
const atLayout = "2006-01-02T15:04:05.999Z07:00"

// FormatAt writes a Unix millisecond time as the file does; 0 is "".
func FormatAt(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(atLayout)
}

// ParseAt reads a time of the file: RFC 3339 or a bare date (midnight UTC); "" is 0.
func ParseAt(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UnixMilli(), nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return 0, fmt.Errorf("time %q is not RFC 3339 or a date", s)
	}
	return t.UnixMilli(), nil
}

// line is one encoded entry with its sort key.
type line struct {
	doc, uid string
	text     []byte
}

// encodeEntries encodes each entry as one canonical JSON line (RFC 8785: sorted keys, no spaces) and sorts the lines
// by document path, then doc_uid, then the line itself.
func encodeEntries[T any](rows []T, doc func(*T) (path, uid string)) ([][]byte, error) {
	lines := make([]line, 0, len(rows))
	for i := range rows {
		b, err := json.Marshal(&rows[i])
		if err != nil {
			return nil, err
		}
		v := jsontext.Value(b)
		if err := v.Canonicalize(); err != nil {
			return nil, err
		}
		p, u := doc(&rows[i])
		lines = append(lines, line{doc: p, uid: u, text: v})
	}
	slices.SortStableFunc(lines, func(a, b line) int {
		return cmp.Or(strings.Compare(a.doc, b.doc), strings.Compare(a.uid, b.uid), bytes.Compare(a.text, b.text))
	})
	out := make([][]byte, 0, len(lines))
	for i := range lines {
		if i > 0 && bytes.Equal(lines[i].text, lines[i-1].text) {
			continue // the same judgment twice says nothing more
		}
		out = append(out, lines[i].text)
	}
	return out, nil
}

// Encode writes f in its canonical form: top-level keys sorted, each kind's entries one per line in a stable order
// (document path, doc_uid, then the entry), every entry with sorted keys. The same judgments always give the same
// bytes, so the file's git diff shows exactly the judgments that changed.
func Encode(f *File) ([]byte, error) {
	kinds := []struct {
		name  string
		lines func() ([][]byte, error)
	}{
		{"doc_overrides", func() ([][]byte, error) {
			return encodeEntries(f.DocOverrides, func(e *DocOverride) (string, string) { return e.Doc, e.DocUID })
		}},
		{"finding_states", func() ([][]byte, error) {
			return encodeEntries(f.FindingStates, func(e *FindingState) (string, string) { return e.Doc, e.DocUID })
		}},
		{"generated_by", nil},
		{"refutations", func() ([][]byte, error) {
			return encodeEntries(f.Refutations, func(*Refutation) (string, string) { return "", "" })
		}},
		{"suppressions", func() ([][]byte, error) {
			return encodeEntries(f.Suppressions, func(e *Suppression) (string, string) { return e.Doc, e.DocUID })
		}},
		{"tripwires", func() ([][]byte, error) {
			return encodeEntries(f.Tripwires, func(*Tripwire) (string, string) { return "", "" })
		}},
		{"verifications", func() ([][]byte, error) {
			return encodeEntries(f.Verifications, func(e *Verification) (string, string) { return e.Doc, e.DocUID })
		}},
		{"version", nil},
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, k := range kinds {
		b.WriteString("  " + strconv.Quote(k.name) + ": ")
		switch k.name {
		case "generated_by":
			s, err := json.Marshal(f.GeneratedBy)
			if err != nil {
				return nil, err
			}
			b.Write(s)
		case "version":
			b.WriteString(strconv.Itoa(f.Version))
		default:
			lines, err := k.lines()
			if err != nil {
				return nil, fmt.Errorf("annotations: encode %s: %w", k.name, err)
			}
			writeArray(&b, lines)
		}
		if i < len(kinds)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
	return b.Bytes(), nil
}

func writeArray(b *bytes.Buffer, lines [][]byte) {
	if len(lines) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteString("[\n")
	for i, l := range lines {
		b.WriteString("    ")
		b.Write(l)
		if i < len(lines)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  ]")
}

// ErrVersion means the file is of a format version this Plumb does not read.
var ErrVersion = errors.New("annotations: unsupported file version")

// Parsed is a file Parse read, with the entries it left out because they are not valid judgments.
type Parsed struct {
	File
	// Skipped counts entries that are not valid (a missing key, an unknown state, a bad time): they are left out,
	// the rest of the file still counts.
	Skipped int
}

// Parse reads a shared annotations file. JSON that does not parse, or another format version, is an error (the
// file is not used at all); an entry that is not a valid judgment is left out and counted in Skipped. Fields this
// version does not know are ignored, so a newer Plumb can add some.
func Parse(data []byte) (*Parsed, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("annotations: %s is not valid JSON: %w", Path, err)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("%w: %d (this Plumb reads version %d)", ErrVersion, f.Version, Version)
	}
	p := &Parsed{File: File{Version: f.Version, GeneratedBy: f.GeneratedBy}}
	p.FindingStates = keepValid(f.FindingStates, validFindingState, &p.Skipped)
	p.Suppressions = keepValid(f.Suppressions, validSuppression, &p.Skipped)
	p.DocOverrides = keepValid(f.DocOverrides, validDocOverride, &p.Skipped)
	p.Verifications = keepValid(f.Verifications, validVerification, &p.Skipped)
	p.Tripwires = keepValid(f.Tripwires, validTripwire, &p.Skipped)
	p.Refutations = keepValid(f.Refutations, validRefutation, &p.Skipped)
	return p, nil
}

func keepValid[T any](rows []T, valid func(*T) error, skipped *int) []T {
	out := make([]T, 0, len(rows))
	for i := range rows {
		if valid(&rows[i]) != nil {
			*skipped++
			continue
		}
		out = append(out, rows[i])
	}
	return out
}
