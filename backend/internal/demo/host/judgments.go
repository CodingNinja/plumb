package host

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
)

// Judgments is the demo's judgment log (findings.setState, today.ack, documents.annotate, Verify, Record as
// refuted …). A judgment hides its subjects from list handlers until it is undone; undo runs the area's own undo
// function, which restores the area's state and publishes the events. There is no undo deadline: the app allows
// unlimited undo within a session (APP_DESIGN 4.11 "⌘Z undo"), so Judgment.UndoUntil is zero.
type Judgments struct {
	clock clock.Clock

	mu     sync.Mutex
	n      int64
	byID   map[string]*judgment
	hidden map[string]int // subject id -> active judgments that cover it
}

// Judgment is one recorded judgment.
type Judgment struct {
	ID       string
	Kind     string
	Subjects []string
	At       time.Time
	Undone   bool
}

type judgment struct {
	Judgment
	undo func() error
}

func newJudgments(c clock.Clock) *Judgments {
	return &Judgments{clock: c, byID: map[string]*judgment{}, hidden: map[string]int{}}
}

// Record logs a judgment of kind over subjects and returns it. The id is deterministic: it depends only on the
// kind, the subjects and how many judgments came before, so a scripted run always yields the same ids. undo, if
// not nil, is called by Undo.
func (j *Judgments) Record(kind string, subjects []string, undo func() error) Judgment {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.n++
	sum := sha256.Sum256([]byte(strconv.FormatInt(j.n, 10) + "\x00" + kind + "\x00" + strings.Join(subjects, "\x00")))
	rec := &judgment{undo: undo}
	rec.ID = "jdg_" + hex.EncodeToString(sum[:6])
	rec.Kind = kind
	rec.Subjects = append([]string(nil), subjects...)
	rec.At = j.clock.Now()
	j.byID[rec.ID] = rec
	for _, s := range rec.Subjects {
		j.hidden[s]++
	}
	return rec.Judgment
}

// Undo reverts the judgment id: not_found for an unknown id, conflict when it was undone already. If the area's
// undo function fails, the judgment stays in force and its error is returned.
func (j *Judgments) Undo(id string) (Judgment, error) {
	j.mu.Lock()
	rec, ok := j.byID[id]
	switch {
	case !ok:
		j.mu.Unlock()
		return Judgment{}, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found.judgment",
			"no judgment "+id, false, map[string]string{"judgment_id": id})
	case rec.Undone:
		j.mu.Unlock()
		return Judgment{}, gen.NewApplicationError(gen.PlumbCodeConflict, "error.judgment_undone",
			"judgment "+id+" was already undone", false, map[string]string{"judgment_id": id})
	}
	rec.Undone = true // claimed: a concurrent Undo of the same id gets conflict
	j.mu.Unlock()
	if rec.undo != nil {
		if err := rec.undo(); err != nil {
			j.mu.Lock()
			rec.Undone = false
			j.mu.Unlock()
			return Judgment{}, err
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, s := range rec.Subjects {
		if j.hidden[s]--; j.hidden[s] <= 0 {
			delete(j.hidden, s)
		}
	}
	return rec.Judgment, nil
}

// Get returns the judgment id.
func (j *Judgments) Get(id string) (Judgment, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	rec, ok := j.byID[id]
	if !ok {
		return Judgment{}, false
	}
	return rec.Judgment, true
}

// Hidden reports whether an active (not undone) judgment covers subject, so list handlers can drop judged items.
func (j *Judgments) Hidden(subject string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.hidden[subject] > 0
}
