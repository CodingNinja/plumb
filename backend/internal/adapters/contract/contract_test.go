package contract_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

func TestRef(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"markdown@3", "ts:swift@1", "heuristic@1", "rule:checkable-sentence@12"} {
		r, err := contract.ParseRef(s)
		if err != nil {
			t.Errorf("ParseRef(%q) = %v", s, err)
			continue
		}
		if r.String() != s {
			t.Errorf("ParseRef(%q).String() = %q", s, r.String())
		}
	}
	for _, s := range []string{"markdown", "markdown@", "markdown@0", "@1", "a b@1", "x@v2"} {
		if _, err := contract.ParseRef(s); !errors.Is(err, doc.ErrInvalid) {
			t.Errorf("ParseRef(%q) = %v, want ErrInvalid", s, err)
		}
	}
	a, b := contract.Ref{Name: "ts:go", Version: 2}, contract.Ref{Name: "ts:go", Version: 10}
	if a.Compare(b) >= 0 || b.Compare(a) <= 0 || a.Compare(contract.Ref{Name: "ts:go", Version: 2}) != 0 {
		t.Errorf("Compare does not order by version")
	}
	if (contract.Ref{Name: "a", Version: 9}).Compare(contract.Ref{Name: "b", Version: 1}) >= 0 {
		t.Errorf("Compare does not order by name first")
	}
}

func TestIDsAndTables(t *testing.T) {
	t.Parallel()
	if len(contract.BuiltinIDs()) != 11 {
		t.Errorf("%d built-in ids, want the 11 rows of the §10.4 table", len(contract.BuiltinIDs()))
	}
	for _, id := range contract.BuiltinIDs() {
		if err := id.Validate(); err != nil {
			t.Error(err)
		}
	}
	for _, id := range []contract.ID{"", "Markdown", "1md", "md_x", "md@1"} {
		if err := id.Validate(); !errors.Is(err, doc.ErrInvalid) {
			t.Errorf("ID(%q).Validate() = %v, want ErrInvalid", id, err)
		}
	}
	if n := len(contract.EdgeTypes()); n != 20 {
		t.Errorf("%d edge types, want the 20 of the relationships.type CHECK", n)
	}
	if n := len(contract.NodeKinds()); n != 14 {
		t.Errorf("%d node kinds, want the 14 of the relationships comment", n)
	}
	if err := contract.EdgeType("references").Validate(); !errors.Is(err, doc.ErrInvalid) {
		t.Errorf("lowercase edge type accepted: %v", err)
	}
}

func TestSniffOf(t *testing.T) {
	t.Parallel()
	big := bytes.Repeat([]byte("a"), contract.SniffLen+10)
	if got := len(contract.SniffOf(big)); got != contract.SniffLen {
		t.Errorf("len(SniffOf(big)) = %d, want %d", got, contract.SniffLen)
	}
	if got := len(contract.SniffOf([]byte("# hi"))); got != 4 {
		t.Errorf("len(SniffOf(short)) = %d, want 4", got)
	}
}

// stub is the smallest Adapter: it proves the interface is implementable
// with value types only and that an Output marshals deterministically.
type stub struct{}

func (stub) ID() contract.ID { return "stub" }
func (stub) Version() int    { return 1 }
func (stub) Match(p core.RepoPath, _ contract.Sniff) (int, bool) {
	return 1, p.Ext() == ".stub"
}

func (stub) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	return contract.Output{
		Content: contract.Content{
			ByteSize: len(in.Bytes), Encoding: doc.EncodingUTF8, LineEndings: doc.LineEndingsLF,
			ParseStatus: doc.ParseComplete, StructureFeatures: []contract.Feature{{Name: "headings", Value: 0}},
		},
		Facts:      []contract.Fact{{Key: "package_manager", Value: "pnpm", RuleID: "rule:lockfile@1"}},
		Edges:      []contract.Edge{{Src: contract.NodeRef{Kind: contract.NodeFile, ID: contract.SelfID}, Type: contract.EdgeConfigures, Dst: contract.NodeRef{Kind: contract.NodeConfigKey, ID: "a.b"}, Tier: contract.TierDirect, Confidence: 1, RuleID: "rule:x@1"}},
		Extractors: []contract.Ref{{Name: "rule:lockfile", Version: 1}},
	}, nil
}

func TestAdapterOutputMarshalsDeterministically(t *testing.T) {
	t.Parallel()
	var a contract.Adapter = stub{}
	p, err := core.ParseRepoPath("x.stub")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Match(p, nil); !ok {
		t.Fatal("stub does not match x.stub")
	}
	in := contract.Input{Path: p, Bytes: []byte("abc"), Sniff: contract.SniffOf([]byte("abc"))}
	out1, err := a.Extract(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := a.Extract(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	j1, err := json.Marshal(out1, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	j2, err := json.Marshal(out2, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(j1, j2) {
		t.Errorf("two extractions marshal differently")
	}
	var back contract.Output
	if err := json.Unmarshal(j1, &back); err != nil {
		t.Fatalf("Output does not round-trip: %v", err)
	}
	if back.Facts[0].Value != "pnpm" || back.Edges[0].Type != contract.EdgeConfigures {
		t.Errorf("round-trip lost fields: %+v", back)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.Extract(ctx, in); !errors.Is(err, context.Canceled) {
		t.Errorf("Extract with a cancelled context = %v", err)
	}
}
