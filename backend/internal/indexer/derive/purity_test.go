package derive_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/reattach"
)

var (
	timeType     = reflect.TypeFor[time.Time]()
	durationType = reflect.TypeFor[time.Duration]()
	clockType    = reflect.TypeFor[clock.Clock]()
	snapshotType = reflect.TypeFor[ledgerview.Snapshot]()
)

// forbidden says why t may not appear in an engine input, or "" when it may.
func forbidden(t reflect.Type) string {
	switch {
	case t == timeType:
		return "time.Time"
	case t == durationType:
		return "time.Duration"
	case t == clockType:
		return "clock.Clock"
	case t == snapshotType:
		return "ledgerview.Snapshot"
	case t.Kind() == reflect.Interface:
		if _, ok := t.MethodByName("Now"); ok {
			return "interface with a Now method"
		}
	}
	if t.Kind() != reflect.Interface && reflect.PointerTo(t).Implements(clockType) {
		return "a type implementing clock.Clock"
	}
	return ""
}

// walk visits every type reachable from t (fields, elements, keys) and returns the paths of forbidden ones.
func walk(t reflect.Type, path string, seen map[reflect.Type]bool) []string {
	if why := forbidden(t); why != "" {
		return []string{fmt.Sprintf("%s: %s", path, why)}
	}
	if seen[t] {
		return nil
	}
	seen[t] = true
	var bad []string
	//nolint:exhaustive // only the kinds that can hold other types matter
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		bad = append(bad, walk(t.Elem(), path+"[]", seen)...)
	case reflect.Map:
		bad = append(bad, walk(t.Key(), path+"[key]", seen)...)
		bad = append(bad, walk(t.Elem(), path+"[]", seen)...)
	case reflect.Struct:
		for f := range t.Fields() {
			bad = append(bad, walk(f.Type, path+"."+f.Name, seen)...)
		}
	}
	return bad
}

func assertPure(t *testing.T, v any) {
	t.Helper()
	typ := reflect.TypeOf(v)
	if bad := walk(typ, typ.String(), map[reflect.Type]bool{}); len(bad) > 0 {
		t.Errorf("%s exposes time, a clock or a ledger handle:\n  %s", typ, strings.Join(bad, "\n  "))
	}
}

// TestL1ContextHasNoTimeClockOrLedger pins never-break rule P1 for L1: an L1 engine cannot see the time or the
// ledger, so it cannot depend on them (AM1 §10.0).
func TestL1ContextHasNoTimeClockOrLedger(t *testing.T) {
	assertPure(t, engine.L1Context{})
}

// TestL2ContextOnlyHasAsOf: L2 engines see time only as the injected AsOf instant (Unix ms), and the ledger only
// through its hash; never a clock or the snapshot itself.
func TestL2ContextOnlyHasAsOf(t *testing.T) {
	assertPure(t, engine.L2Context{})
	f, ok := reflect.TypeFor[engine.L2Context]().FieldByName("AsOf")
	if !ok {
		t.Fatal("L2Context has no AsOf field")
	}
	if f.Type.Kind() != reflect.Int64 {
		t.Errorf("L2Context.AsOf is %s, want int64 (Unix ms)", f.Type)
	}
}

// TestEngineInputsHaveNoTimeClockOrLedger covers the input types of the existing engines.
func TestEngineInputsHaveNoTimeClockOrLedger(t *testing.T) {
	assertPure(t, docid.Input{})
	assertPure(t, reattach.Input{})
}

// TestPurityWalkerCatchesViolations makes sure the walker itself bites.
func TestPurityWalkerCatchesViolations(t *testing.T) {
	type nower interface{ Now() int }
	cases := map[string]any{
		"time":     struct{ T time.Time }{},
		"duration": struct{ D []time.Duration }{},
		"clock":    struct{ C clock.Clock }{},
		"fixed":    struct{ C clock.Fixed }{},
		"snapshot": struct{ L *ledgerview.Snapshot }{},
		"now":      struct{ M map[string]nower }{},
		"nested":   struct{ In struct{ T *time.Time } }{},
	}
	for name, v := range cases {
		typ := reflect.TypeOf(v)
		if len(walk(typ, name, map[reflect.Type]bool{})) == 0 {
			t.Errorf("%s: violation not detected", name)
		}
	}
}
