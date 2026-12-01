package sysgraph

import "testing"

func TestM89CodeEdgesBesideDocEdges(t *testing.T) {
	in := &Input{
		Systems: []System{
			{Key: "billing", Title: "Billing", Roots: []string{"billing"}},
			{Key: "accounts", Title: "Accounts", Roots: []string{"accounts"}},
		},
		Docs: []Doc{{ID: "d1", Path: "billing/README.md"}},
		Refs: []Ref{{Doc: "d1", DstPath: "accounts/ledger.go", Line: 3}},
		Imports: []Import{
			{From: "billing/invoice.go", To: "accounts/ledger.go", Line: 5},
			{From: "billing/tax.go", To: "accounts/ledger.go", Line: 4},
			{From: "billing/tax.go", To: "billing/invoice.go", Line: 6}, // inside one system: no edge
			{From: "vendor/x.go", To: "accounts/ledger.go", Line: 1},    // in no system: no edge
		},
	}
	g := Derive(in)
	if len(g.Edges) != 2 {
		t.Fatalf("edges %+v", g.Edges)
	}
	code, doc := g.Edges[0], g.Edges[1]
	if code.Kind != EdgeKindCode || code.Basis != BasisCodeImports || code.Count != 2 || code.Strength != 1 ||
		code.Label != "Billing's code uses Accounts" || code.From != "billing" || code.To != "accounts" {
		t.Fatalf("code edge %+v", code)
	}
	if code.Evidence[0].Text != "billing/invoice.go (line 5) imports accounts/ledger.go" || code.Evidence[0].Kind != KindCodeImport {
		t.Fatalf("code evidence %+v", code.Evidence)
	}
	if doc.Kind != EdgeKindDoc || doc.Count != 1 || doc.Strength != 1 {
		t.Fatalf("doc edge %+v (each kind is scaled on its own)", doc)
	}
}
