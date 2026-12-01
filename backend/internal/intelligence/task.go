// Package intelligence is plumbd's AI job queue (APP_DESIGN §11, AM1 §5.7): the task catalogue and its output
// schemas, the router (tiers, the on-device-only rule, fallback to the queue, route provenance), the cache by input
// hash, the evidence validator, the scheduler gate and the worker protocol the providers speak. Providers are
// workers: the Mac app registers as the Foundation Models worker while it runs; Null and Replay are in-process
// workers for tests and CI. Every result is a hypothesis; nothing here is ever shown as fact, and every caller
// works when AI is off (nothing is queued then).
package intelligence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
)

// TaskID names a task (§11.4).
type TaskID string

// The six v1 tasks (M9, PO 2026-11-26).
const (
	TaskDocSummarize        TaskID = "doc.summarize"
	TaskChangeExplain       TaskID = "change.explain"
	TaskAnswerCite          TaskID = "answer.cite"
	TaskDuplicateAdjudicate TaskID = "duplicate.adjudicate"
	TaskContradictionCheck  TaskID = "contradiction.check"
	TaskFixPromptDraft      TaskID = "fix.prompt.draft"
)

// Tier is what a task needs, never which provider runs it (ideas.router: Fast / Balanced / Deep).
type Tier string

// The tiers. In v1 every tier maps to the on-device model.
const (
	TierFast     Tier = "fast"
	TierBalanced Tier = "balanced"
	TierDeep     Tier = "deep"
)

// Priority orders the queue: lower runs first.
type Priority int

// The priorities of §11.1, interactive first.
const (
	PriorityInteractive Priority = iota
	PriorityVisible
	PriorityInbox
	PriorityAgentReview
	PriorityBackfill
	PrioritySpeculative
)

var priorityNames = [...]string{"interactive", "visible", "inbox", "agent_review", "backfill", "speculative"}

func (p Priority) String() string {
	if p < 0 || int(p) >= len(priorityNames) {
		return fmt.Sprintf("priority(%d)", int(p))
	}
	return priorityNames[p]
}

// ParsePriority reads a priority name; ok is false for an unknown one.
func ParsePriority(s string) (Priority, bool) {
	i := slices.Index(priorityNames[:], s)
	return Priority(i), i >= 0
}

// Audience is the lens parameter of the summary, change and briefing tasks; "developer" when unset.
type Audience string

// DefaultAudience is the audience of a task that has none.
const DefaultAudience Audience = "developer"

// Subject is what a result is about: a document, a change, a finding, an area question.
type Subject struct {
	Kind string `json:"kind"` // "doc" | "change" | "finding" | "area" | "briefing" (an open string)
	ID   string `json:"id"`
}

// Evidence is one citable item of a task's input. Outputs cite evidence by its position in Input.Evidence
// (0-based); the validator drops every citation that does not resolve to one.
type Evidence struct {
	// Ref is the evidence's stable id in the index ("doc:<uid>#S3", "finding:<id>", "commit:<oid>").
	Ref string `json:"ref"`
	// Hash is the content hash of the evidence's source (part of the input hash).
	Hash string `json:"hash,omitempty"`
	// Text is the evidence text the model sees (untrusted repository content).
	Text string `json:"text"`
	// Role groups evidence inside one input ("old" / "new" for change.explain, "a" / "b" for contradiction.check,
	// the candidate number for duplicate.adjudicate); empty when the task has one group.
	Role string `json:"role,omitempty"`
}

// Input is one task's input: what the worker is given and what its output is checked against.
type Input struct {
	Task     TaskID   `json:"task"`
	RepoID   string   `json:"repo_id"`
	Subject  Subject  `json:"subject"`
	Audience Audience `json:"audience,omitempty"`
	// Payload is the task's own fields (a question, a finding's title, the candidate count), as JSON.
	Payload json.RawMessage `json:"payload,omitempty"`
	// Evidence is the only material the output may cite.
	Evidence []Evidence `json:"evidence"`
}

// Hash is sha256 over the canonical JSON of the input (the repository and subject excluded, so the same content
// in two places shares one cached result).
func (in *Input) Hash() string {
	type ev struct {
		Ref, Hash, Text, Role string
	}
	canon := struct {
		Task     TaskID
		Audience Audience
		Payload  json.RawMessage
		Evidence []ev
	}{Task: in.Task, Audience: in.audience(), Payload: canonicalJSON(in.Payload)}
	for _, e := range in.Evidence {
		canon.Evidence = append(canon.Evidence, ev{e.Ref, e.Hash, e.Text, e.Role})
	}
	b, _ := json.Marshal(canon) // plain structs: cannot fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (in *Input) audience() Audience {
	if in.Audience == "" {
		return DefaultAudience
	}
	return in.Audience
}

// canonicalJSON re-encodes raw with sorted object keys, so key order never changes a hash.
func canonicalJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	b, err := json.Marshal(sortKeys(v)) // encoding/json sorts map keys
	if err != nil {
		return raw
	}
	return b
}

func sortKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			t[k] = sortKeys(t[k])
		}
		return t
	case []any:
		for i := range t {
			t[i] = sortKeys(t[i])
		}
		return t
	default:
		return v
	}
}

// Spec is one task's catalogue entry (§11.1 IntelligenceTask without the Swift generics).
type Spec struct {
	ID TaskID
	// PromptVersion bumps on any change to the task's instructions, schema or examples; it is part of the cache key.
	PromptVersion       int
	OutputSchemaVersion int
	Tier                Tier
	DefaultPriority     Priority
	// MaxEvidence bounds Input.Evidence (the input budget is the worker's; this bound keeps offers small).
	MaxEvidence int
	// validate checks and cleans a worker's output for in (validate.go).
	validate func(in *Input, raw json.RawMessage) (Checked, error)
}

// specs is the v1 task catalogue (§11.4, M9 task set).
var specs = map[TaskID]*Spec{
	TaskDocSummarize:        {ID: TaskDocSummarize, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityBackfill, MaxEvidence: 120, validate: validateSummary},
	TaskChangeExplain:       {ID: TaskChangeExplain, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityInbox, MaxEvidence: 120, validate: validateChange},
	TaskAnswerCite:          {ID: TaskAnswerCite, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityInteractive, MaxEvidence: 40, validate: validateAnswer},
	TaskDuplicateAdjudicate: {ID: TaskDuplicateAdjudicate, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityInbox, MaxEvidence: 30, validate: validateDuplicate},
	TaskContradictionCheck:  {ID: TaskContradictionCheck, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityBackfill, MaxEvidence: 12, validate: validateContradiction},
	TaskFixPromptDraft:      {ID: TaskFixPromptDraft, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierBalanced, DefaultPriority: PriorityInteractive, MaxEvidence: 20, validate: validateFixPrompt},
}

// Lookup returns the catalogue entry of id.
func Lookup(id TaskID) (*Spec, bool) {
	s, ok := specs[id]
	return s, ok
}

// Tasks lists the catalogue's task ids, sorted.
func Tasks() []TaskID {
	ids := make([]TaskID, 0, len(specs))
	for id := range specs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// ErrUnknownTask is returned for a task id the catalogue does not have.
var ErrUnknownTask = errors.New("intelligence: unknown task")

// Check validates in against its task's catalogue entry.
func (in *Input) Check() (*Spec, error) {
	spec, ok := Lookup(in.Task)
	switch {
	case !ok:
		return nil, fmt.Errorf("%w %q", ErrUnknownTask, in.Task)
	case in.RepoID == "" || in.Subject.Kind == "" || in.Subject.ID == "":
		return nil, errors.New("intelligence: an input needs a repository and a subject")
	case len(in.Evidence) == 0:
		return nil, errors.New("intelligence: an input needs evidence")
	case len(in.Evidence) > spec.MaxEvidence:
		return nil, fmt.Errorf("intelligence: %s takes at most %d evidence items, got %d", in.Task, spec.MaxEvidence, len(in.Evidence))
	}
	return spec, nil
}
