package briefing

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	"plumb.app/backend/internal/engines/judged"
)

// The measured key: `plumb finding-key` writes each run's precision by rule to answerkey.json (KeyFile). That file is
// two things at once: the baseline the next run compares against (a drop warns), and the table plumbd judges with
// (it is built into the binary, so a rule under 90% there is judge-only in the app).

// KeyFile is where the measured key lives, relative to the backend folder.
const KeyFile = "internal/engines/briefing/answerkey.json"

//go:embed answerkey.json
var measuredKeyJSON []byte

type keyFileRule struct {
	Real  int `json:"real"`
	Total int `json:"total"`
}

type keyFileDoc struct {
	// Repo is the repository the key was labelled on.
	Repo string                 `json:"repo"`
	Rules map[string]keyFileRule `json:"rules"`
}

func decodeKey(b []byte) (map[string]judged.Precision, error) {
	var d keyFileDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	if len(d.Rules) == 0 {
		return nil, fmt.Errorf("the measured key lists no rules")
	}
	m := make(map[string]judged.Precision, len(d.Rules))
	for n, r := range d.Rules {
		m[n] = judged.Precision{Real: r.Real, Total: r.Total}
	}
	return m, nil
}

// MeasuredKey is the precision table from the last saved answer-key run, as built into this binary. If the file
// cannot be read it falls back to judged.AnswerKey, so a broken file never makes an untrusted rule trusted.
func MeasuredKey() map[string]judged.Precision {
	m, err := decodeKey(measuredKeyJSON)
	if err != nil {
		return judged.AnswerKey
	}
	return m
}

// LoadKey reads a saved key (the baseline for the next run). A missing file is no baseline: nil, no error.
func LoadKey(path string) (map[string]judged.Precision, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeKey(b)
}

// SaveKey writes the run's precision as the measured key: the next run's baseline and plumbd's table.
func SaveKey(path, repo string, m map[string]judged.Precision) error {
	d := keyFileDoc{Repo: repo, Rules: make(map[string]keyFileRule, len(m))}
	for n, p := range m {
		d.Rules[n] = keyFileRule{Real: p.Real, Total: p.Total}
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// SameKey reports whether two tables hold the same measurements; the gate uses it to say the saved key is out of date.
func SameKey(a, b map[string]judged.Precision) bool {
	if len(a) != len(b) {
		return false
	}
	for n, p := range a {
		if q, ok := b[n]; !ok || q != p {
			return false
		}
	}
	return true
}
