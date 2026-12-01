package actor

import "testing"

func TestKindValid(t *testing.T) {
	for _, k := range []Kind{Human, Companion, Agent} {
		if !k.Valid() {
			t.Errorf("%q.Valid() = false", k)
		}
	}
	for _, k := range []Kind{"", "user", "Human"} {
		if k.Valid() {
			t.Errorf("%q.Valid() = true", k)
		}
	}
}

func TestLocalOwner(t *testing.T) {
	// AM1 §6.2: locally the ids are "local" and "user:local", the same strings internal/server already sends.
	want := Actor{Org: "local", Subject: "user:local", Kind: Human}
	if got := LocalOwner(); got != want {
		t.Errorf("LocalOwner() = %+v, want %+v", got, want)
	}
}
