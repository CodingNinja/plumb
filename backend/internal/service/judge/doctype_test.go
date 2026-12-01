package judge

import (
	"context"
	"testing"
	"time"
)

type fakeTyper struct {
	calls  int
	typ    string
	device bool
}

func (f *fakeTyper) ID() string     { return "fake" }
func (f *fakeTyper) OnDevice() bool { return f.device }
func (f *fakeTyper) TypeDoc(context.Context, string, string) (string, string, error) {
	f.calls++
	return f.typ, "Hand-over notes.\nSecond line.", nil
}

func TestTypeDocumentOncePerContent(t *testing.T) {
	st := &MemDocTypeStore{}
	m := &fakeTyper{typ: "Handoff", device: true}
	now := time.Unix(1, 0)
	a, ok := TypeDocument(context.Background(), st, m, false, "handoffs/a.md", "text", now)
	if !ok || a.Type != "handoff" || a.Summary != "Hand-over notes." {
		t.Fatalf("got %+v %v", a, ok)
	}
	// the same content under another path is not asked again
	if _, ok := TypeDocument(context.Background(), st, m, false, "copy/b.md", "text", now); !ok || m.calls != 1 {
		t.Fatalf("asked %d times", m.calls)
	}
}

func TestTypeDocumentRefusals(t *testing.T) {
	ctx := context.Background()
	if _, ok := TypeDocument(ctx, &MemDocTypeStore{}, &fakeTyper{typ: "handoff"}, false, "a.md", "x", time.Now()); ok {
		t.Error("hosted model used without consent")
	}
	if _, ok := TypeDocument(ctx, &MemDocTypeStore{}, &fakeTyper{typ: "poem", device: true}, false, "a.md", "x", time.Now()); ok {
		t.Error("unknown type accepted")
	}
	if _, ok := TypeDocument(ctx, &MemDocTypeStore{}, nil, false, "a.md", "x", time.Now()); ok {
		t.Error("typed without a model")
	}
}

func TestFileDocTypeStore(t *testing.T) {
	st := FileDocTypeStore{Dir: t.TempDir()}
	h := DocTypeHash("x")
	if err := st.Put(context.Background(), DocTyping{Hash: h, Type: "log"}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.Get(context.Background(), h)
	if err != nil || !ok || got.Type != "log" {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
}
