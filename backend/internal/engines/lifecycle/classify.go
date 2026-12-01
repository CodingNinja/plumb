package lifecycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Result is a stance or a lifecycle_base with the basis string that explains it (lifecycle_base_basis).
type Result struct {
	Value string
	Basis string
}

// Plan is the task counts and commit times the completion rule needs. Times are Unix seconds; HasTimes is false
// when the last-change commit or the tip commit is unknown (no completion by age then).
type Plan struct {
	TasksTotal, TasksChecked int
	LastChangedAt, TipAt     int64
	HasTimes                 bool
}

// Supersession says another document explicitly supersedes this one: By is the superseding document's path ("" when
// the statement names a document the snapshot does not hold) and Source says where it was written (Source*).
type Supersession struct {
	By     string
	Source Source
}

// Input is everything Stance and Base read about one document.
type Input struct {
	// Path is the repository path; Intent the intent column the intent engine wrote; Language the doc_language
	// ("" is unknown and counts as English, like the intent engine).
	Path, Intent, Language string
	// Frontmatter is the parsed frontmatter object, nil for none.
	Frontmatter map[string]any
	// Features are the structure features by name (future_modal_ratio is the modality cue).
	Features map[string]float64
	Plan     Plan
	// Superseded is set when a SUPERSEDES edge (or an ADR status) says another document replaced this one.
	Superseded *Supersession
}

// Completion returns tasks_checked / tasks_total; ok is false when the document has no tasks.
func Completion(total, checked int) (c float64, ok bool) {
	if total <= 0 {
		return 0, false
	}
	return float64(checked) / float64(total), true
}

// DaysUnchanged returns the whole days from the last change to the tip, 0 when unknown or negative.
func (p Plan) DaysUnchanged() int {
	if !p.HasTimes || p.TipAt <= p.LastChangedAt {
		return 0
	}
	return int((p.TipAt - p.LastChangedAt) / secondsPerDay)
}

// PlanCompleted applies the §10.6 rule: a plan with completion >= CompletionMin whose last change is at least
// UnchangedDaysMin days before the snapshot tip's commit (Unix seconds, so the rule stays L1) is completed.
func PlanCompleted(intent string, p Plan) bool {
	if intent != "plan" || !p.HasTimes {
		return false
	}
	c, ok := Completion(p.TasksTotal, p.TasksChecked)
	return ok && c >= CompletionMin && p.TipAt-p.LastChangedAt >= UnchangedDaysMin*secondsPerDay
}

// ArchivePath returns the archive directory the path lies under ("" for none).
func ArchivePath(path string) string {
	segs := strings.Split(path, "/")
	for i := range len(segs) - 1 { // directories only, never the file name
		s := strings.ToLower(segs[i])
		for _, d := range ArchiveDirs {
			if s == d {
				return strings.Join(segs[:i+1], "/") + "/"
			}
		}
	}
	return ""
}

// statusBase maps a normalised frontmatter status word to a lifecycle_base value.
var statusBase = map[string]string{
	"active": Active, "current": Active, "accepted": Active, "approved": Active, "stable": Active,
	"completed": Completed, "complete": Completed, "done": Completed, "implemented": Completed,
	"shipped": Completed, "finished": Completed, "closed": Completed,
	"superseded": Superseded, "replaced": Superseded, "obsolete": Superseded,
	"archived": Archived, "archive": Archived, "deprecated": Archived,
	"historical": Historical, "legacy": Historical, "outdated": Historical, "rejected": Historical,
	"withdrawn": Historical, "abandoned": Historical, "cancelled": Historical, "canceled": Historical,
}

// statusStance maps a normalised frontmatter status word to a stance, for the words that say when a document
// applies: future for work not done yet, past for work or text that is over.
var statusStance = map[string]string{
	"draft": StanceFuture, "proposed": StanceFuture, "proposal": StanceFuture, "planned": StanceFuture,
	"rfc": StanceFuture, "wip": StanceFuture, "in_progress": StanceFuture, "under_review": StanceFuture,
	"completed": StancePast, "complete": StancePast, "done": StancePast, "implemented": StancePast,
	"shipped": StancePast, "finished": StancePast, "closed": StancePast,
	"superseded": StancePast, "replaced": StancePast, "obsolete": StancePast, "archived": StancePast,
	"deprecated": StancePast, "historical": StancePast, "legacy": StancePast, "outdated": StancePast,
	"rejected": StancePast, "withdrawn": StancePast, "abandoned": StancePast, "cancelled": StancePast,
	"canceled": StancePast,
	"active":   StanceCurrent, "current": StanceCurrent, "accepted": StanceCurrent, "approved": StanceCurrent,
	"stable": StanceCurrent,
}

var stances = map[string]bool{StanceCurrent: true, StanceFuture: true, StancePast: true, StanceMixed: true}

// normWord lower-cases s and joins its words with underscores ("In Progress" is "in_progress").
func normWord(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == '-' || r == '_' }), "_")
}

// fmString returns the string value of a frontmatter key, case-insensitively by key.
func fmString(fm map[string]any, key string) (string, bool) {
	for _, k := range slices.Sorted(maps.Keys(fm)) {
		if strings.EqualFold(k, key) {
			s, ok := fm[k].(string)
			return strings.TrimSpace(s), ok && strings.TrimSpace(s) != ""
		}
	}
	return "", false
}

// Stance returns the stance (§10.7) in this order: an explicit frontmatter stance, then a frontmatter status that
// says when the document applies; an archive path or a completed plan (past); the plan and design_proposal
// intents (future); a future-modal ratio above FutureModalMin (future); otherwise current. "mixed" is only ever an
// explicit frontmatter value; the AI refinement is v1.1.
func Stance(in *Input) Result {
	if v, ok := fmString(in.Frontmatter, "stance"); ok && stances[strings.ToLower(v)] {
		return Result{strings.ToLower(v), BasisFrontmatter + " stance: " + strings.ToLower(v)}
	}
	if v, ok := fmString(in.Frontmatter, "status"); ok {
		if s, known := statusStance[normWord(v)]; known {
			return Result{s, BasisFrontmatter + " status: " + normWord(v)}
		}
	}
	if d := ArchivePath(in.Path); d != "" {
		return Result{StancePast, BasisArchivePath + ": " + d}
	}
	if PlanCompleted(in.Intent, in.Plan) {
		return Result{StancePast, BasisPlanCompletion}
	}
	if in.Intent == "plan" || in.Intent == "design_proposal" {
		return Result{StanceFuture, BasisIntent + ": " + in.Intent}
	}
	if englishOrUnknown(in.Language) && in.Features["future_modal_ratio"] > FutureModalMin {
		return Result{StanceFuture, fmt.Sprintf("%s: future modals %.2f", BasisModality, in.Features["future_modal_ratio"])}
	}
	return Result{StanceCurrent, BasisDefault}
}

func englishOrUnknown(lang string) bool {
	l := strings.ToLower(lang)
	return l == "" || l == "en" || strings.HasPrefix(l, "en-") || strings.HasPrefix(l, "en_")
}

// Base returns the lifecycle_base (§10.7) in this order: a frontmatter status that names a lifecycle value; an
// explicit supersession (another document SUPERSEDES this one); an archive path (archived); the plan completion
// rule (completed); historical when stance is past; otherwise active. stance is Stance(in).Value.
func Base(in *Input, stance string) Result {
	if v, ok := fmString(in.Frontmatter, "status"); ok {
		if b, known := statusBase[normWord(v)]; known {
			return Result{b, BasisFrontmatter + " status: " + normWord(v)}
		}
	}
	if s := in.Superseded; s != nil {
		detail := string(s.Source)
		if s.By != "" {
			detail += ", by " + s.By
		}
		return Result{Superseded, BasisSupersession + ": " + detail}
	}
	if d := ArchivePath(in.Path); d != "" {
		return Result{Archived, BasisArchivePath + ": " + d}
	}
	if PlanCompleted(in.Intent, in.Plan) {
		return Result{Completed, BasisPlanCompletion}
	}
	if stance == StancePast {
		return Result{Historical, BasisStancePast}
	}
	return Result{Active, BasisDefault}
}
