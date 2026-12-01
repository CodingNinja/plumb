package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
)

// KeySeparator separates the parts of a fingerprint's input (ASCII unit separator, 0x1F). Candidate.Validate
// refuses keys that contain it, so the layout is unambiguous.
const KeySeparator = 0x1F

// Fingerprint returns a finding's stable identity (§9.1.1): the lower-case hex sha256 of
//
//	rule.Name() 0x1F subjectKey 0x1F evidenceKey
//
// as UTF-8 bytes. The rule enters by name, without its version, so a rule version bump keeps every finding's
// triage state. This layout is permanent: ledger.finding_states join on it (decisions/m4-03-fingerprints.md).
func Fingerprint(rule RuleID, subjectKey, evidenceKey string) string {
	h := sha256.New()
	h.Write([]byte(rule.Name()))
	h.Write([]byte{KeySeparator})
	h.Write([]byte(subjectKey))
	h.Write([]byte{KeySeparator})
	h.Write([]byte(evidenceKey))
	return hex.EncodeToString(h.Sum(nil))
}

// evidenceRecord is the canonical form of one Evidence for EvidenceHash. Its field names, their order and the
// always-present zero values are part of the permanent layout (decisions/m4-03-fingerprints.md).
type evidenceRecord struct {
	Kind       string         `json:"kind"`
	Path       string         `json:"path"`
	ContentOID string         `json:"content_oid"`
	CommitOID  string         `json:"commit_oid"`
	SymbolKey  string         `json:"symbol_key"`
	StartLine  int            `json:"start_line"`
	EndLine    int            `json:"end_line"`
	Excerpt    string         `json:"excerpt"`
	Detail     jsontext.Value `json:"detail"`
}

// EvidenceHash returns the lower-case hex sha256 of a finding's evidence in canonical form: each Evidence becomes
// the JSON object {"kind","path","content_oid","commit_oid","symbol_key","start_line","end_line","excerpt",
// "detail"} (every field present; detail is null when nil, else its RFC 8785 canonical form), encoded with json/v2
// Deterministic; the encodings are sorted bytewise and hashed as one compact JSON array. The hash is therefore
// independent of the evidence order. It fails on a string that is not valid UTF-8 or a detail that is not valid
// JSON. This layout is permanent: ledger finding states reopen when it changes (decisions/m4-03-fingerprints.md).
func EvidenceHash(evidence []Evidence) (string, error) {
	encoded := make([][]byte, 0, len(evidence))
	for i := range evidence {
		e := &evidence[i]
		rec := evidenceRecord{
			Kind: string(e.Kind), Path: e.Path, ContentOID: e.ContentOID, CommitOID: e.CommitOID,
			SymbolKey: e.SymbolKey, StartLine: e.StartLine, EndLine: e.EndLine, Excerpt: e.Excerpt,
			Detail: jsontext.Value("null"),
		}
		if e.Detail != nil {
			d, err := canonical(e.Detail)
			if err != nil {
				return "", fmt.Errorf("engine: evidence %d: detail: %w", i, err)
			}
			rec.Detail = d
		}
		b, err := json.Marshal(rec, json.Deterministic(true))
		if err != nil {
			return "", fmt.Errorf("engine: evidence %d: %w", i, err)
		}
		encoded = append(encoded, b)
	}
	slices.SortFunc(encoded, bytes.Compare)
	h := sha256.New()
	h.Write([]byte{'['})
	for i, b := range encoded {
		if i > 0 {
			h.Write([]byte{','})
		}
		h.Write(b)
	}
	h.Write([]byte{']'})
	return hex.EncodeToString(h.Sum(nil)), nil
}

// canonical returns the RFC 8785 canonical form of v without changing v.
func canonical(v jsontext.Value) (jsontext.Value, error) {
	c := slices.Clone(v)
	if err := c.Canonicalize(); err != nil {
		return nil, err
	}
	return c, nil
}
