package gm_test

import (
	"testing"

	"plumb.app/backend/internal/markdown/gm"
)

func TestGoldmarkSlugsAreOff(t *testing.T) {
	t.Parallel()
	src := []byte("# Hello World\n\n## Custom {#given}\n")
	root := gm.Parse(src)
	h := root.FirstChild()
	if _, ok := h.AttributeString("id"); ok {
		t.Error("goldmark assigned an automatic heading id; Plumb slugs headings itself")
	}
	id, ok := h.NextSibling().AttributeString("id")
	if b, isBytes := id.([]byte); !ok || !isBytes || string(b) != "given" {
		t.Errorf("custom {#given} id = %v, %v; want given", id, ok)
	}
}
