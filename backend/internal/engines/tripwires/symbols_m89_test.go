package tripwires

import "testing"

func TestM89KeywordMatchesSymbolName(t *testing.T) {
	tws := []Tripwire{{ID: "t1", DecisionKey: "d1", Kind: KindKeyword, Pattern: "payments", Enabled: true}}
	src := &Sources{Symbols: []SymbolName{
		{Path: "a.go", Line: 3, Name: "ProcessPayments", Qualified: "pay.ProcessPayments"},
		{Path: "b.py", Line: 9, Name: "process_payments"},
		{Path: "c.go", Line: 1, Name: "Paymentsx"},
	}}
	hits := Check(tws, src)
	if len(hits) != 2 || hits[0].Source != SourceSymbol || hits[0].Path != "a.go" || hits[1].Path != "b.py" {
		t.Fatalf("hits = %+v", hits)
	}
}
