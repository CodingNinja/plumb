package main

import (
	"strings"
	"testing"
)

// The same answer written in another member order hashes the same; a changed value hashes differently, and
// compare fails on it and names where it differs.
func TestCompareCatchesAChangedAnswer(t *testing.T) {
	a, err := canonical([]byte(`{"items":[{"title":"Weather","n":1}],"next_cursor":""}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := canonical([]byte(`{ "next_cursor": "", "items": [ {"n": 1, "title": "Weather"} ] }`))
	c, _ := canonical([]byte(`{"items":[{"title":"Weather","n":2}],"next_cursor":""}`))
	if hashOf(opAnswer([][]byte{a})) != hashOf(opAnswer([][]byte{b})) {
		t.Fatalf("member order changed the hash: %s vs %s", a, b)
	}
	if hashOf(opAnswer([][]byte{a})) == hashOf(opAnswer([][]byte{c})) {
		t.Fatal("a changed value kept the hash")
	}
	if d := firstDifference(opAnswer([][]byte{a}), opAnswer([][]byte{c})); !strings.Contains(d, "[0].items[0].n") {
		t.Fatalf("first difference: %q", d)
	}
	op := func(h string) *Result {
		return &Result{Label: "x", Ops: []*OpResult{{Name: "today", Hash: h, Stable: true, Idle: &Stats{}}}}
	}
	if got := compareResults(op(hashOf(a)), op(hashOf(b))); got != 0 {
		t.Fatalf("same answers: compare returned %d", got)
	}
	if got := compareResults(op(hashOf(a)), op(hashOf(c))); got != 1 {
		t.Fatalf("different answers: compare returned %d, want 1", got)
	}
}
