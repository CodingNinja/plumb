package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
)

// Layer is one layer's values for one scope target (the service, or one repository), already validated.
type Layer struct {
	Source Source
	Values map[string]any
}

// Value is one resolved setting.
type Value struct {
	Key    string
	Value  any
	Source Source
	// Locked says a layer above the user's set it (environment, flag or policy): the app cannot change it.
	Locked bool
}

// Resolve returns every key of scope in schema order with the value of the highest layer that sets it. Layers are
// given lowest first; the default layer is implicit. A value that does not validate against its key is ignored
// (its layer was written by an older or newer Plumb): the next lower layer wins.
func Resolve(scope Scope, layers ...Layer) []Value {
	keys := KeysOf(scope)
	out := make([]Value, 0, len(keys))
	for i := range keys {
		k := &keys[i]
		v := Value{Key: k.Name, Value: k.Default, Source: SourceDefault}
		for _, l := range layers {
			raw, ok := l.Values[k.Name]
			if !ok {
				continue
			}
			nv, err := k.Validate(raw)
			if err != nil {
				continue
			}
			v.Value, v.Source, v.Locked = nv, l.Source, v.Locked || l.Source.Locks()
		}
		out = append(out, v)
	}
	return out
}

// Map returns the resolved values by key.
func Map(vs []Value) map[string]any {
	m := make(map[string]any, len(vs))
	for _, v := range vs {
		m[v.Key] = v.Value
	}
	return m
}

// EnvName is the environment variable of a key: PLUMB_SETTING_ and the key in upper case with '.' as '_'
// (index.worktrees is PLUMB_SETTING_INDEX_WORKTREES).
func EnvName(key string) string {
	return "PLUMB_SETTING_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// EnvLayer reads the environment layer of scope from environ (os.Environ's form). A malformed value is an error;
// the other values still apply.
func EnvLayer(scope Scope, environ []string) (Layer, error) {
	env := map[string]string{}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "PLUMB_SETTING_") {
			env[k] = v
		}
	}
	l := Layer{Source: SourceEnv, Values: map[string]any{}}
	var errs []error
	for _, k := range KeysOf(scope) {
		text, ok := env[EnvName(k.Name)]
		if !ok {
			continue
		}
		v, err := k.Parse(text)
		if err != nil {
			errs = append(errs, fmt.Errorf("$%s: %w", EnvName(k.Name), err))
			continue
		}
		l.Values[k.Name] = v
	}
	return l, errors.Join(errs...)
}

// FlagLayer reads the -setting key=value flags of scope. A key of another scope is skipped; an unknown key or a
// malformed value is an error.
func FlagLayer(scope Scope, flags []string) (Layer, error) {
	l := Layer{Source: SourceFlag, Values: map[string]any{}}
	var errs []error
	for _, f := range flags {
		name, text, ok := strings.Cut(f, "=")
		if !ok {
			errs = append(errs, fmt.Errorf("-setting %q: want key=value", f))
			continue
		}
		k, ok := Lookup(strings.TrimSpace(name))
		if !ok {
			errs = append(errs, fmt.Errorf("-setting %q: unknown setting", name))
			continue
		}
		if k.Scope != scope {
			continue
		}
		v, err := k.Parse(text)
		if err != nil {
			errs = append(errs, fmt.Errorf("-setting %s: %w", name, err))
			continue
		}
		l.Values[k.Name] = v
	}
	return l, errors.Join(errs...)
}

// Revision is a short, stable digest of a user layer's values: settings.update's if_revision compares it, so a
// change made from another window in the meantime is not overwritten.
func Revision(values map[string]any) string {
	if values == nil {
		values = map[string]any{}
	}
	b, err := json.Marshal(values, json.Deterministic(true))
	if err != nil {
		b = []byte(fmt.Sprint(values))
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
