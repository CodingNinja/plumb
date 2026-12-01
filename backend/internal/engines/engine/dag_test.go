package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func cols(names ...string) []Column {
	out := make([]Column, len(names))
	for i, n := range names {
		out[i] = Column(n)
	}
	return out
}

func rules(ids ...string) []RuleID {
	out := make([]RuleID, len(ids))
	for i, id := range ids {
		out[i] = MustRuleID(id)
	}
	return out
}

// dagSpecs is a cut-down §8.6 DAG: L1 links, dups, intent, stance, lifecycle_base; L2 lifecycle_judged, validity,
// freshness, authority, lifecycle_final, findings and topics (with the label).
func dagSpecs() []Spec {
	spec := func(name string, layer Layer, reads, writes []Column, rs []RuleID) Spec {
		sp := Spec{Name: name, Version: 1, Pack: PackCore, Layer: layer, Reads: reads, Writes: writes, Rules: rs}
		if slices.Contains(reads, "relationships.type") {
			sp.SharedReads = rules("links@1", "duplication.section@1")
		}
		return sp
	}
	return []Spec{
		spec("refs", L1, cols("links.target_path", "link_resolutions.status"),
			cols("relationships.type", "relationships.dst_id"), rules("links@1")),
		spec("dups", L1, cols("contents.minhash", "sections.simhash"), cols("relationships.type"),
			rules("duplication.section@1")),
		spec("intent", L1, cols("contents.frontmatter", "snapshot_documents.path"),
			cols("snapshot_documents.intent", "snapshot_documents.intent_basis"), nil),
		spec("stance", L1, cols("snapshot_documents.intent", "sections.heading"), cols("snapshot_documents.stance"), nil),
		spec("lifecycle", L1,
			cols("snapshot_documents.stance", "snapshot_documents.intent", "contents.tasks_total", "relationships.type"),
			cols("snapshot_documents.lifecycle_base", "relationships.type"), rules("lifecycle.supersedes@1")),
		spec("judged", L2, cols("snapshot_documents.lifecycle_base", "ledger.doc_overrides"),
			cols("snapshot_documents.lifecycle_judged"), nil),
		spec("validity", L2, cols("relationships.type", "ledger.verifications"), cols("doc_scores.validity"), nil),
		spec("freshness", L2,
			cols("doc_scores.validity", "snapshot_documents.lifecycle_judged", "commits.committer_time",
				"ledger.finding_states"),
			cols("doc_scores.freshness", "doc_scores.freshness_band", "candidates.staleness.freshness@3"),
			rules("freshness@3", "staleness.freshness@3")),
		spec("authority", L2, cols("doc_scores.freshness", "doc_scores.validity", "snapshot_documents.lifecycle_judged"),
			cols("doc_scores.authority"), nil),
		spec("final", L2,
			cols("snapshot_documents.lifecycle_judged", "doc_scores.freshness_band", "doc_scores.validity"),
			cols("snapshot_documents.lifecycle_final", "snapshot_documents.lifecycle_final_basis"), nil),
		spec("integrity", L2, cols("link_resolutions.status", "link_resolutions.renamed_to"),
			cols("candidates.integrity.broken_link@1", "evidence.excerpt"), rules("integrity.broken_link@1")),
		spec("findings", L2,
			cols("candidates.integrity.broken_link@1", "candidates.staleness.freshness@3", "ledger.suppressions"),
			cols("findings.fingerprint", "finding_evidence.evidence_id"), nil),
		spec("topics", L2, cols("doc_scores.authority", "snapshot_documents.lifecycle_final"),
			cols("topic_clusters.label", "snapshot_documents.authority_label"), rules("authority.competing_descriptions@1")),
	}
}

var wantOrder = []string{
	"dups", "intent", "refs", "stance", "lifecycle",
	"integrity", "judged", "validity", "freshness", "authority", "final", "findings", "topics",
}

func specNames(specs []Spec) []string {
	out := make([]string, len(specs))
	for i := range specs {
		out[i] = specs[i].Name
	}
	return out
}

func TestValidateOrder(t *testing.T) {
	order, err := Validate(dagSpecs(), InputColumns())
	if err != nil {
		t.Fatal(err)
	}
	if got := specNames(order); !slices.Equal(got, wantOrder) {
		t.Fatalf("order\n got %v\nwant %v", got, wantOrder)
	}
	if order, err := Validate(nil, InputColumns()); err != nil || len(order) != 0 {
		t.Errorf("Validate(nil) = %v, %v", order, err)
	}
}

// TestValidateOrderIsDeterministic shuffles the specs 20 times (a fixed xorshift sequence: no math/rand in an
// engine package) and expects the same order every time.
func TestValidateOrderIsDeterministic(t *testing.T) {
	x := uint64(0x9E3779B97F4A7C15)
	next := func(n int) int {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		return int(x>>1) % n // x>>1 fits an int
	}
	seen := map[string]bool{}
	for range 20 {
		specs := dagSpecs()
		for i := len(specs) - 1; i > 0; i-- {
			j := next(i + 1)
			specs[i], specs[j] = specs[j], specs[i]
		}
		seen[strings.Join(specNames(specs), ",")] = true
		in := slices.Clone(specs)
		order, err := Validate(specs, InputColumns())
		if err != nil {
			t.Fatal(err)
		}
		if got := specNames(order); !slices.Equal(got, wantOrder) {
			t.Fatalf("input %v\ngave %v\nwant %v", specNames(in), got, wantOrder)
		}
		if !slices.EqualFunc(specs, in, func(a, b Spec) bool { return a.Name == b.Name }) {
			t.Fatal("Validate reordered its input")
		}
	}
	if len(seen) < 15 {
		t.Errorf("only %d distinct permutations", len(seen))
	}
}

// TestInvariant15FreshnessReadingLifecycleFinal is §15.3 invariant #15: a test engine that reads lifecycle_final
// from freshness fails startup (lifecycle_final reads freshness's band, so it is a cycle).
func TestInvariant15FreshnessReadingLifecycleFinal(t *testing.T) {
	specs := dagSpecs()
	for i := range specs {
		if specs[i].Name == "freshness" {
			specs[i].Reads = append(specs[i].Reads, "snapshot_documents.lifecycle_final")
		}
	}
	order, err := Validate(specs, InputColumns())
	if !errors.Is(err, ErrCycle) || order != nil {
		t.Fatalf("Validate = %v, %v; want ErrCycle", specNames(order), err)
	}
	for _, want := range []string{
		"final -> freshness -> final",
		"freshness reads snapshot_documents.lifecycle_final from final",
		"final reads doc_scores.freshness_band from freshness",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

// TestValidateSharedChains: engines that each read earlier edges and write their own rows (the §8.6 chain) are no
// cycle, and L2 rows of a shared table never constrain an L1 reader.
func TestValidateSharedChains(t *testing.T) {
	rel := cols("relationships.type")
	chain := func(name string, layer Layer, reads, owns string) Spec {
		s := Spec{Name: name, Version: 1, Pack: PackCore, Layer: layer, Reads: rel, Writes: rel, Rules: rules(owns)}
		if reads != "" {
			s.SharedReads = rules(reads)
		} else {
			s.Reads = nil
		}
		return s
	}
	t.Run("three reader-writers", func(t *testing.T) {
		specs := []Spec{
			chain("claims", L1, "lifecycle.supersedes@1", "claims.stale@1"),
			chain("links", L1, "", "links@1"),
			chain("lifecycle", L1, "links@1", "lifecycle.supersedes@1"),
			chain("evidence", L1, "claims.stale@1", "evidence.link@1"),
		}
		order, err := Validate(specs, InputColumns())
		if err != nil {
			t.Fatal(err)
		}
		if got, want := specNames(order), []string{"links", "lifecycle", "claims", "evidence"}; !slices.Equal(got, want) {
			t.Errorf("order = %v, want %v", got, want)
		}
	})
	t.Run("a real cycle through rules is still one", func(t *testing.T) {
		specs := []Spec{
			chain("a", L1, "b.rule@1", "a.rule@1"),
			chain("b", L1, "a.rule@1", "b.rule@1"),
		}
		if _, err := Validate(specs, InputColumns()); !errors.Is(err, ErrCycle) {
			t.Errorf("Validate = %v, want a cycle", err)
		}
	})
	t.Run("L1 reader beside an L2 writer", func(t *testing.T) {
		specs := []Spec{
			chain("links", L1, "", "links@1"),
			chain("orphans", L1, "links@1", "orphan.rows@1"),
			chain("validity", L2, "links@1", "verified.against@1"),
		}
		order, err := Validate(specs, InputColumns())
		if err != nil {
			t.Fatal(err)
		}
		if got, want := specNames(order), []string{"links", "orphans", "validity"}; !slices.Equal(got, want) {
			t.Errorf("order = %v, want %v", got, want)
		}
	})
	t.Run("L2 reader follows L2 and L1 owners", func(t *testing.T) {
		specs := []Spec{
			chain("zeta", L1, "", "links@1"),
			chain("beta", L2, "gamma.rule@1", "beta.rule@1"),
			chain("gamma", L2, "links@1", "gamma.rule@1"),
		}
		order, err := Validate(specs, InputColumns())
		if err != nil {
			t.Fatal(err)
		}
		if got, want := specNames(order), []string{"zeta", "gamma", "beta"}; !slices.Equal(got, want) {
			t.Errorf("order = %v, want %v", got, want)
		}
	})
}

func TestValidateErrors(t *testing.T) {
	edit := func(name string, f func(*Spec)) func([]Spec) []Spec {
		return func(specs []Spec) []Spec {
			for i := range specs {
				if specs[i].Name == name {
					f(&specs[i])
				}
			}
			return specs
		}
	}
	add := func(s Spec) func([]Spec) []Spec {
		if s.Pack == "" {
			s.Pack = PackCore
		}
		if s.Version == 0 {
			s.Version = 1
		}
		return func(specs []Spec) []Spec { return append(specs, s) }
	}
	reads := func(name string, c ...string) func([]Spec) []Spec {
		return edit(name, func(s *Spec) { s.Reads = append(s.Reads, cols(c...)...) })
	}
	writes := func(name string, c ...string) func([]Spec) []Spec {
		return edit(name, func(s *Spec) { s.Writes = append(s.Writes, cols(c...)...) })
	}
	cases := []struct {
		name   string
		change func([]Spec) []Spec
		is     error
		want   []string
	}{
		{
			"cycle of three", edit("validity", func(s *Spec) { s.Reads = append(s.Reads, "doc_scores.authority") }),
			ErrCycle,
			[]string{
				"validity -> freshness -> authority -> validity",
				"validity reads doc_scores.authority from authority",
			},
		},
		{"self read", reads("stance", "snapshot_documents.stance"), ErrCycle, []string{"stance -> stance"}},
		{
			"two writers", writes("authority", "doc_scores.validity"), ErrTwoWriters,
			[]string{"doc_scores.validity is written by authority and validity"},
		},
		{
			"input written", writes("intent", "snapshot_documents.path"), ErrTwoWriters,
			[]string{"snapshot_documents.path is an input", "written by intent"},
		},
		{
			"shared writer without rules", add(Spec{Name: "edges", Layer: L1, Writes: cols("relationships.type")}),
			ErrSpec,
			[]string{"edges writes the shared column relationships.type but declares no rule"},
		},
		{
			"rule declared twice", edit("integrity", func(s *Spec) { s.Rules = append(s.Rules, MustRuleID("links@1")) }),
			ErrDuplicateRule,
			[]string{"links@1 is declared by integrity and refs"},
		},
		{
			"duplicate name across packs", add(Spec{Name: "dups", Pack: "extra", Layer: L1}), ErrDuplicateEngine,
			[]string{`"dups" is declared twice`, `"core"`, `"extra"`},
		},
		{
			"unwritten column", reads("authority", "doc_scores.decay_risk"), ErrUnwritten,
			[]string{"authority reads doc_scores.decay_risk, which no engine writes and which is not an input"},
		},
		{
			"unwritten candidates", reads("findings", "candidates.orphan.no_inbound@1"), ErrUnwritten,
			[]string{"findings reads candidates.orphan.no_inbound@1"},
		},
		{
			"diagnostic column is no input", reads("intent", "contents.parsed_at"), ErrUnwritten,
			[]string{"intent reads contents.parsed_at"},
		},
		{
			"L1 reads an L2 column", reads("stance", "snapshot_documents.lifecycle_judged"), ErrLayer,
			[]string{"L1 engine stance reads the L2 column snapshot_documents.lifecycle_judged"},
		},
		{
			"L1 reads an L2 table", reads("stance", "doc_scores.freshness"), ErrLayer,
			[]string{"L1 engine stance reads the L2 column doc_scores.freshness"},
		},
		{"L1 reads what the L2 islands engine writes", func(specs []Spec) []Spec {
			specs = add(Spec{
				Name: "islands", Layer: L2, Reads: cols("relationships.type"), SharedReads: rules("links@1"),
				Writes: cols("islands.label"),
			})(specs)
			return reads("stance", "islands.label")(specs)
		}, ErrLayer, []string{"L1 engine stance reads the L2 column islands.label"}},
		{
			"L1 reads the ledger", reads("intent", "ledger.doc_overrides"), ErrLayer,
			[]string{"L1 engine intent reads ledger.doc_overrides"},
		},
		{
			"L1 reads candidates", reads("intent", "candidates.integrity.broken_link@1"), ErrLayer,
			[]string{"L1 engine intent reads candidates.integrity.broken_link@1"},
		},
		{
			"L1 writes an L2 column", writes("intent", "snapshot_documents.authority_contested"), ErrLayer,
			[]string{"L1 engine intent writes snapshot_documents.authority_contested"},
		},
		{"L1 writes candidates", edit("dups", func(s *Spec) {
			s.Writes = append(s.Writes, "candidates.duplication.exact@1")
			s.Rules = append(s.Rules, MustRuleID("duplication.exact@1"))
		}), ErrLayer, []string{"L1 engine dups writes candidates.duplication.exact@1"}},
		{
			"writes the ledger", writes("findings", "ledger.finding_states"), ErrLayer,
			[]string{"findings writes ledger.finding_states: derivation never writes the ledger"},
		},
		{
			"candidates of a foreign rule", writes("integrity", "candidates.integrity.broken_anchor@1"), ErrLayer,
			[]string{"integrity writes candidates.integrity.broken_anchor@1 but does not declare rule"},
		},
		{
			"ambiguous shared read", edit("lifecycle", func(s *Spec) { s.SharedReads = nil }), ErrSpec,
			[]string{"lifecycle@1: reads a shared column but names no rule in SharedReads"},
		},
		{
			"shared reads without a shared column",
			edit("stance", func(s *Spec) { s.SharedReads = rules("links@1") }), ErrSpec,
			[]string{"stance@1: names SharedReads but reads no shared column"},
		},
		{
			"shared rule nobody writes", edit("lifecycle", func(s *Spec) {
				s.Reads = append(s.Reads, "evidence.excerpt")
				s.SharedReads = append(s.SharedReads, MustRuleID("ghost@1"))
			}), ErrUnwritten, []string{"lifecycle reads evidence.excerpt rows of rule ghost@1, which no engine writes"},
		},
		{
			"L1 reads L2 rule rows", func(specs []Spec) []Spec {
				specs = add(Spec{
					Name: "gate", Layer: L2, Reads: cols("relationships.type"), SharedReads: rules("links@1"),
					Writes: cols("relationships.dst_id"), Rules: rules("verified.against@1"),
				})(specs)
				return edit("lifecycle", func(s *Spec) {
					s.SharedReads = append(s.SharedReads, MustRuleID("verified.against@1"))
				})(specs)
			}, ErrLayer, []string{"L1 engine lifecycle reads rule verified.against@1, which the L2 engine gate owns"},
		},
		{
			"L2 writes an L1 column", writes("freshness", "snapshot_documents.intent"), ErrLayer,
			[]string{"L2 engine freshness writes snapshot_documents.intent, an L1 column"},
		},
		{"bad name", add(Spec{Name: "Refs2", Layer: L1}), ErrSpec, []string{`name "Refs2"`}},
		{"bad version", edit("refs", func(s *Spec) { s.Version = 0 }), ErrSpec, []string{"version 0"}},
		{"no pack", edit("refs", func(s *Spec) { s.Pack = "" }), ErrSpec, []string{`pack ""`}},
		{"bad layer", edit("refs", func(s *Spec) { s.Layer = "L3" }), ErrSpec, []string{`layer "L3"`}},
		{"bad column", reads("refs", "nodot"), ErrSpec, []string{`reads "nodot"`}},
		{"duplicate read", reads("refs", "links.target_path"), ErrSpec, []string{"reads links.target_path twice"}},
		{
			"duplicate rule in a spec", edit("refs", func(s *Spec) { s.Rules = append(s.Rules, s.Rules[0]) }), ErrSpec,
			[]string{"declares rule links@1 twice"},
		},
		{
			"zero rule", edit("refs", func(s *Spec) { s.Rules = append(s.Rules, RuleID{}) }), ErrSpec,
			[]string{"zero rule id"},
		},
	}
	for _, c := range cases {
		order, err := Validate(c.change(dagSpecs()), InputColumns())
		if !errors.Is(err, c.is) || order != nil {
			t.Errorf("%s: Validate = %v, %v; want %v", c.name, specNames(order), err, c.is)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: error %q does not contain %q", c.name, err, w)
			}
		}
	}
}
