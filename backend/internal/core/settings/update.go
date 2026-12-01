package settings

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Errors of Update; test with errors.Is.
var (
	// ErrConflict means the stored values changed since the revision the change was made against.
	ErrConflict = errors.New("settings: changed since you looked")
	// ErrLocked means a layer above the user's (environment, flag or policy) sets the key.
	ErrLocked = errors.New("settings: locked")
	// ErrInvalid means a change names an unknown key, a key of another scope, or a value the key does not allow.
	ErrInvalid = errors.New("settings: invalid change")
)

// View is the resolved settings of one scope target.
type View struct {
	Scope Scope
	// RepoID is set for ScopeRepo.
	RepoID string
	// Revision is the revision of the user layer (Revision).
	Revision string
	Values   []Value
	// IndexLocation is the service's data folder (ScopeService only; read only).
	IndexLocation string
}

// Change is one requested change. Reset (or a nil Value) removes the user's value, so the key falls back to the
// layers below.
type Change struct {
	Key   string
	Value any
	Reset bool
}

// Outcome is what an update did.
type Outcome struct {
	View View
	// Changed are the keys whose resolved value changed, in schema order.
	Changed []string
	// Reindex are the changed keys that need the index updated (Key.Reindex).
	Reindex []string
	// JobID is the index job started for Reindex, if any.
	JobID string
}

// Plan validates changes against scope, the current user layer and the resolved values (whose Locked comes from
// the layers above the user's), and returns the new user layer. ifRevision, when not empty, must equal
// Revision(user). It changes nothing it is given.
func Plan(scope Scope, user map[string]any, resolved []Value, changes []Change, ifRevision string) (map[string]any, error) {
	if ifRevision != "" && ifRevision != Revision(user) {
		return nil, ErrConflict
	}
	locked := map[string]bool{}
	for _, v := range resolved {
		locked[v.Key] = v.Locked
	}
	next := maps.Clone(user)
	if next == nil {
		next = map[string]any{}
	}
	for _, c := range changes {
		k, ok := Lookup(c.Key)
		if !ok {
			return nil, fmt.Errorf("%w: unknown setting %q", ErrInvalid, c.Key)
		}
		if k.Scope != scope {
			return nil, fmt.Errorf("%w: %s is a %s setting", ErrInvalid, c.Key, k.Scope)
		}
		if locked[c.Key] {
			return nil, fmt.Errorf("%w: %s", ErrLocked, c.Key)
		}
		if c.Reset || c.Value == nil {
			delete(next, c.Key)
			continue
		}
		v, err := k.Validate(c.Value)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		next[c.Key] = v
	}
	return next, nil
}

// Diff returns the keys whose value differs between two resolutions of the same scope, and those of them that need
// a re-index, in schema order.
func Diff(before, after []Value) (changed, reindex []string) {
	old := Map(before)
	for _, v := range after {
		if Equal(old[v.Key], v.Value) {
			continue
		}
		changed = append(changed, v.Key)
		if k, ok := Lookup(v.Key); ok && k.Reindex {
			reindex = append(reindex, v.Key)
		}
	}
	return changed, reindex
}

// Strings returns a string list value of m (nil when absent or of another type).
func Strings(m map[string]any, key string) []string {
	s, _ := m[key].([]string)
	return slices.Clone(s)
}

// Int returns an int value of m (0 when absent).
func Int(m map[string]any, key string) int64 {
	n, _ := asInt(m[key])
	return n
}

// String returns a string value of m ("" when absent).
func String(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// Normalise returns the values of m (as decoded from JSON: numbers as float64, lists as []any) that are valid for
// their keys, normalised. Unknown keys and invalid values are dropped: they come from another version of Plumb or a
// hand edit, and the layers below apply instead.
func Normalise(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for name, raw := range m {
		k, ok := Lookup(name)
		if !ok {
			continue
		}
		if v, err := k.Validate(raw); err == nil {
			out[name] = v
		}
	}
	return out
}
