package judge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
)

// StalePromptVersion is part of the content hash: raising it asks the model again for every document.
const StalePromptVersion = "stale-1"

// ChangedCode is code the document describes that changed since the document was last checked.
type ChangedCode struct {
	Path string
	Diff string // the changed lines, as a unified diff
}

// Contradiction is one sentence of the document that the changed code now contradicts.
type Contradiction struct {
	Sentence string `json:"sentence"` // quoted from the document, word for word
	Code     string `json:"code"`     // quoted from the diff, word for word
	Path     string `json:"path"`     // the changed file the code quote comes from
	Fix      string `json:"fix"`      // what to change, in plain words
}

// StaleVerdict is what the model said about one document and its changed code.
type StaleVerdict struct {
	Hash           string          `json:"hash"`
	Contradictions []Contradiction `json:"contradictions"`
	Model          string          `json:"model"`
	OnDevice       bool            `json:"on_device"`
	CheckedAt      time.Time       `json:"checked_at"`
	PromptVer      string          `json:"prompt_version"`
}

// StaleModel finds the sentences of a document that changed code contradicts. It is a stronger model than the
// document typer: an adapter over the intelligence router.
type StaleModel interface {
	ID() string
	OnDevice() bool
	Contradictions(ctx context.Context, path, text string, changed []ChangedCode) ([]Contradiction, error)
}

// StaleStore keeps verdicts by content hash.
type StaleStore interface {
	Get(ctx context.Context, hash string) (StaleVerdict, bool, error)
	Put(ctx context.Context, v StaleVerdict) error
}

// StaleHash is the content hash of a document and its changed code: the same words and the same changes are
// judged once.
func StaleHash(text string, changed []ChangedCode) string {
	h := sha256.New()
	h.Write([]byte(StalePromptVersion + "\x00" + text))
	for _, c := range changed {
		h.Write([]byte("\x00" + c.Path + "\x00" + c.Diff))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// StaleReport is the outcome for one document.
type StaleReport struct {
	// Report is true when at least one sentence is contradicted: only then is there a finding.
	Report         bool
	Contradictions []Contradiction
	// Judged is false when no model was ready: the caller keeps the document's "might be out of date" score and
	// says the check is waiting, rather than claiming the document is fine.
	Judged bool
}

// CheckStale decides whether a document is out of date. It names the sentences that the changed code now
// contradicts, each with the code quote and the fix. A document whose sentences still hold is not reported. A
// quote that is not really in the document or the diff is dropped (evidence decides, not the model). With no
// model, or a hosted one when hosted is false, nothing is stored and Judged is false.
func CheckStale(ctx context.Context, st StaleStore, m StaleModel, hosted bool, path, text string, changed []ChangedCode, now time.Time) StaleReport {
	if len(changed) == 0 {
		return StaleReport{Judged: true}
	}
	hash := StaleHash(text, changed)
	if v, ok, err := st.Get(ctx, hash); err == nil && ok {
		return StaleReport{Report: len(v.Contradictions) > 0, Contradictions: v.Contradictions, Judged: true}
	}
	if m == nil || (!m.OnDevice() && !hosted) {
		return StaleReport{}
	}
	raw, err := m.Contradictions(ctx, path, text, changed)
	if err != nil {
		return StaleReport{}
	}
	kept := verifyContradictions(raw, text, changed)
	_ = st.Put(ctx, StaleVerdict{Hash: hash, Contradictions: kept, Model: m.ID(), OnDevice: m.OnDevice(), CheckedAt: now, PromptVer: StalePromptVersion})
	return StaleReport{Report: len(kept) > 0, Contradictions: kept, Judged: true}
}

// verifyContradictions keeps only contradictions whose sentence is in the document, whose code quote is in the
// named file's diff, and that say what to change.
func verifyContradictions(in []Contradiction, text string, changed []ChangedCode) []Contradiction {
	doc := foldText(text)
	var out []Contradiction
	for _, c := range in {
		s, code, fix := strings.TrimSpace(c.Sentence), strings.TrimSpace(c.Code), strings.TrimSpace(c.Fix)
		if s == "" || code == "" || fix == "" || !strings.Contains(doc, foldText(s)) {
			continue
		}
		i := slices.IndexFunc(changed, func(x ChangedCode) bool {
			return (c.Path == "" || x.Path == c.Path) && strings.Contains(foldText(x.Diff), foldText(code))
		})
		if i < 0 {
			continue
		}
		out = append(out, Contradiction{Sentence: s, Code: code, Path: changed[i].Path, Fix: fix})
	}
	return out
}

func foldText(s string) string {
	s = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'").Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}

// StaleTitle is the plain-words headline of an out-of-date finding.
func StaleTitle(path string, n int) string {
	if n == 1 {
		return path + " says something the code no longer does"
	}
	return path + " says " + itoa(n) + " things the code no longer does"
}

// StaleBody is the finding's body: each sentence quoted, the code that contradicts it, and what to change.
func StaleBody(cs []Contradiction) string {
	var b strings.Builder
	for i, c := range cs {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("The document says: \"" + c.Sentence + "\"\nBut " + c.Path + " now has: " + c.Code + "\nChange: " + c.Fix)
	}
	return b.String()
}

// StaleWaiting is said while no model has checked the document, so nothing claims it is fine or wrong.
const StaleWaiting = "Waiting to check whether this document still matches the code it describes."

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}
