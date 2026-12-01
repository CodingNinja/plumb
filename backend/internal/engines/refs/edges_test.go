package refs

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func base() Link {
	return Link{Doc: "d1", DocPath: "docs/a.md", ContentOID: "c1", Kind: "inline", Raw: "[b](b.md)", Written: "b.md", Line: 3}
}

// TestEdgesPerStatus: every link_resolutions status, once. Only ok and ok_not_checked_out give an edge.
func TestEdgesPerStatus(t *testing.T) {
	statuses := map[string]bool{
		"ok": true, "ok_not_checked_out": true,
		"missing_file": false, "missing_anchor": false, "case_mismatch": false, "ambiguous": false, "outside_repo": false,
		"ignored_target": false, "external_unchecked": false, "external_ok": false, "external_broken": false,
		"missing_symbol": false, "missing_command": false,
	}
	for status, want := range statuses {
		t.Run(status, func(t *testing.T) {
			l := base()
			l.Status, l.TargetDoc, l.TargetFile = status, "d2", "docs/b.md"
			got := Edges([]Link{l})
			if (len(got) == 1) != want || len(got) > 1 {
				t.Fatalf("Edges = %v, want an edge: %v", got, want)
			}
		})
	}
}

func TestEdgeShapes(t *testing.T) {
	doc := base()
	doc.Status, doc.TargetDoc, doc.TargetFile = "ok", "d2", "docs/b.md"
	file := base()
	file.Status, file.TargetFile, file.Raw, file.Line = "ok_not_checked_out", "src/main.go", "[m](../src/main.go)", 5
	sym := base()
	sym.Kind, sym.Status, sym.TargetSymbolKey, sym.Raw, sym.Line = "symbol_mention", "ok", "src/main.go::Run", "`Run`", 7
	cases := []struct {
		name string
		l    Link
		typ  engine.EdgeType
		dst  engine.Node
		ev   engine.EvidenceKind
	}{
		{"doc", doc, engine.EdgeReferences, engine.Node{Kind: engine.NodeDoc, ID: "d2"}, engine.EvidenceLink},
		{"file", file, engine.EdgeReferences, engine.Node{Kind: engine.NodeFile, ID: "src/main.go"}, engine.EvidenceLink},
		{"symbol", sym, engine.EdgeMentions, engine.Node{Kind: engine.NodeSymbol, ID: "src/main.go::Run"}, engine.EvidenceSymbolMatch},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Edges([]Link{c.l})
			if len(got) != 1 {
				t.Fatalf("Edges = %v", got)
			}
			e := got[0]
			if e.Src != (engine.Node{Kind: engine.NodeDoc, ID: "d1"}) || e.Type != c.typ || e.Dst != c.dst {
				t.Errorf("edge = %+v", e)
			}
			if e.Tier != engine.Direct || e.Confidence != 1 {
				t.Errorf("tier %v confidence %v", e.Tier, e.Confidence)
			}
			ev := e.Evidence
			if ev == nil || ev.Kind != c.ev || ev.Path != "docs/a.md" || ev.StartLine != c.l.Line || ev.EndLine != c.l.Line ||
				ev.ContentOID != "c1" || ev.Excerpt != c.l.Raw {
				t.Errorf("evidence = %+v", ev)
			}
		})
	}
	if ev := Edges([]Link{sym})[0].Evidence; ev.SymbolKey != "src/main.go::Run" {
		t.Errorf("symbol evidence key = %q", ev.SymbolKey)
	}
}

func TestEdgeTiers(t *testing.T) {
	mk := func(kind, written, file string, mut func(*Link)) Link {
		l := base()
		l.Kind, l.Written, l.Status, l.TargetFile = kind, written, "ok", file
		if mut != nil {
			mut(&l)
		}
		return l
	}
	cases := []struct {
		name  string
		l     Link
		tier  engine.Tier
		match string
	}{
		{"explicit link", mk("inline", "../src/a.go", "src/a.go", nil), engine.Direct, MatchExplicit},
		{"wikilink", mk("wikilink", "b", "docs/b.md", nil), engine.Direct, MatchExplicit},
		{"exact path mention", mk("path_mention", "src/a.go", "src/a.go", nil), engine.Direct, MatchExact},
		{"exact path mention with ./", mk("path_mention", "./src/a.go", "src/a.go", nil), engine.Direct, MatchExact},
		{"suffix path mention", mk("path_mention", "a.go", "src/a.go", nil), engine.Structural, MatchSuffix},
		{"directory link", mk("inline", "../src", "src", func(l *Link) { l.TargetIsDir = true }), engine.Structural, MatchDirectory},
		{"directory mention", mk("path_mention", "src/", "src", func(l *Link) { l.TargetIsDir = true }), engine.Structural, MatchDirectory},
		{"one symbol", mk("symbol_mention", "", "", func(l *Link) { l.TargetSymbolKey = "a.go::F" }), engine.Direct, MatchExact},
		{"several symbols", mk("symbol_mention", "", "", func(l *Link) { l.TargetSymbolKey, l.Ambiguous = "a.go::F", true }), engine.Structural, MatchAmbiguous},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Edges([]Link{c.l})
			if len(got) != 1 {
				t.Fatalf("Edges = %v", got)
			}
			wantConf := ConfidenceDirect
			if c.tier == engine.Structural {
				wantConf = ConfidenceStructural
			}
			if got[0].Tier != c.tier || got[0].Confidence != wantConf {
				t.Errorf("tier %v confidence %v", got[0].Tier, got[0].Confidence)
			}
			if d := string(got[0].Evidence.Detail); d != `{"match":"`+c.match+`"}` {
				t.Errorf("detail = %s", d)
			}
		})
	}
	t.Run("path mention evidence kind", func(t *testing.T) {
		if k := Edges([]Link{cases[2].l})[0].Evidence.Kind; k != engine.EvidencePathMention {
			t.Errorf("kind = %q", k)
		}
	})
}

func TestEdgesNone(t *testing.T) {
	self := base()
	self.Status, self.TargetDoc = "ok", "d1"
	selfFile := base()
	selfFile.Status, selfFile.TargetFile = "ok", "docs/a.md"
	url := base()
	url.Kind, url.Status = "url_mention", "ok"
	cmd := base()
	cmd.Kind, cmd.Status = "command_mention", "ok"
	noTarget := base()
	noTarget.Status = "ok"
	noSymbol := base()
	noSymbol.Kind, noSymbol.Status = "symbol_mention", "ok"
	for name, l := range map[string]Link{"self": self, "self file": selfFile, "url": url, "command": cmd, "no target": noTarget, "no symbol": noSymbol} {
		if got := Edges([]Link{l}); len(got) != 0 {
			t.Errorf("%s: Edges = %v", name, got)
		}
	}
}

// TestEdgesOnePerTarget: several links to one target give one edge with the strongest tier, explicit first.
func TestEdgesOnePerTarget(t *testing.T) {
	mention := base()
	mention.Kind, mention.Written, mention.Status, mention.TargetFile, mention.Line = "path_mention", "b.md", "ok", "docs/b.md", 1
	explicit := base()
	explicit.Status, explicit.TargetFile, explicit.Line = "ok", "docs/b.md", 9
	early := explicit
	early.Line = 2
	got := Edges([]Link{mention, explicit, early})
	if len(got) != 1 {
		t.Fatalf("Edges = %v", got)
	}
	if got[0].Evidence.Kind != engine.EvidenceLink || got[0].Evidence.StartLine != 2 {
		t.Errorf("kept evidence %+v, want the explicit link on line 2", got[0].Evidence)
	}
	strong := mention
	strong.Written = "docs/b.md"
	weak := mention
	weak.Written = "b.md"
	if e := Edges([]Link{weak, strong}); len(e) != 1 || e[0].Tier != engine.Direct {
		t.Errorf("exact mention must beat suffix mention: %v", e)
	}
}

func TestExcerptCut(t *testing.T) {
	l := base()
	l.Status, l.TargetFile = "ok", "docs/b.md"
	l.Raw = strings.Repeat("é", engine.MaxExcerpt+50)
	got := Edges([]Link{l})[0].Evidence.Excerpt
	if n := len([]rune(got)); n != engine.MaxExcerpt {
		t.Errorf("excerpt has %d characters", n)
	}
}

// TestEdgesDeterministic: any input order gives the same sorted edges, and they pass the store's validation shape.
func TestEdgesDeterministic(t *testing.T) {
	var in []Link
	for _, doc := range []string{"d3", "d1", "d2"} {
		for _, f := range []string{"z.go", "a.go", "m.md"} {
			l := base()
			l.Doc, l.DocPath, l.Status, l.TargetFile, l.Line = doc, doc+".md", "ok", f, len(f)
			in = append(in, l)
		}
	}
	want := Edges(in)
	if len(want) != 9 {
		t.Fatalf("len = %d", len(want))
	}
	for i := 1; i < len(want); i++ {
		if compareEdges(want[i-1], want[i]) >= 0 {
			t.Fatalf("edges %d and %d out of order", i-1, i)
		}
	}
	for i := range 20 {
		shuffled := slices.Clone(in)
		slices.Reverse(shuffled)
		if i%2 == 1 {
			shuffled = append(shuffled[3:], shuffled[:3]...)
		}
		got := Edges(shuffled)
		if len(got) != len(want) {
			t.Fatalf("len = %d", len(got))
		}
		for j := range got {
			if !reflect.DeepEqual(got[j], want[j]) {
				t.Fatalf("shuffle %d: edge %d differs", i, j)
			}
		}
	}
	for _, e := range want {
		if !e.Type.Valid() || !e.Src.Kind.Valid() || !e.Dst.Kind.Valid() || !e.Tier.Valid() || e.Evidence.Kind != engine.EvidenceLink {
			t.Errorf("invalid edge %+v", e)
		}
	}
}
