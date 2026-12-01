package knowledge

import "testing"

// A count nobody can check is not an answer: the freshness tool names what a signal counted.
func TestSignalTextNamesWhatItCounted(t *testing.T) {
	ex := explain(`{"freshness":{"signals":[
		{"id":"missing","points":40,"detail":"2 referenced items no longer exist","items":["old/setup.md","lib/gone.py"]},
		{"id":"churn","points":30,"detail":"2 of 3 dependencies changed (weighted drift 0.50)","top":[{"path":"core/units.py"},{"symbol":"convert"}]},
		{"id":"age","points":1,"detail":"30 days"}]}}`)
	want := []string{
		"2 referenced items no longer exist: old/setup.md, lib/gone.py",
		"2 of 3 dependencies changed (weighted drift 0.50); most changed: core/units.py, convert",
		"30 days",
	}
	for i := range ex.Freshness.Signals {
		if got := ex.Freshness.Signals[i].text(); got != want[i] {
			t.Errorf("signal %d: %q, want %q", i, got, want[i])
		}
	}
	long := signal{Detail: "12 referenced items no longer exist"}
	for i := 0; i < 12; i++ {
		long.Items = append(long.Items, "f")
	}
	if got, want := long.text(), "12 referenced items no longer exist: f, f, f, f, f, f, f, f and 4 more"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
