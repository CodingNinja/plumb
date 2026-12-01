package claims

import (
	"testing"

	"plumb.app/backend/internal/markdown/doc"
)

// vocabularyDoc mirrors the epistemicVocabulary fixture: three adopted label styles and one
// stray READ in an instruction.
func vocabularyDocs() map[string][]doc.TextBlock {
	li := func(parts ...part) doc.TextBlock { return blk(doc.TextListItem, 1, parts...) }
	cell := func(s string) doc.TextBlock { return blk(doc.TextTableCell, 1, tx(s)) }
	return map[string][]doc.TextBlock{
		"session1": {
			li(tx("[READ] The gateway link came up after the second power cycle.")),
			li(tx("[INFERRED] The bench supply sags when the display wakes.")),
			li(tx("OWNER-STATED: the rig stays on the garage circuit.")),
		},
		"session2": {
			li(tx("(READ) The gateway probably drops frames above the sample rate.")),
			li(tx("(INFERRED) The decoder queue is deeper than the pipeline needs.")),
			li(tx("OWNER-STATED: the test vehicle is back on Friday.")),
		},
		"session3": {
			cell("Label"), cell("[READ]"), cell("The status lights stay green for the whole run."),
			cell("[INFERRED]"), cell("OWNER-STATED"), cell("the display brightness is fixed at night."),
		},
		"checklist": {
			blk(doc.TextListItem, 1, tx("Operators must READ the bench checklist before every flash.")),
		},
		"bold": {
			blk(doc.TextParagraph, 1, sg("READ"), tx(": the link is up.")),
			blk(doc.TextParagraph, 1, sg("INFERRED:"), tx(" the queue is deep.")),
			blk(doc.TextParagraph, 1, tx("Plain "), sg("READ"), tx(" in the middle.")),
			blk(doc.TextParagraph, 1, tx("OPEN QUESTION — who owns the rig?")),
			blk(doc.TextParagraph, 1, tx("The READ-only mode and UNKNOWNS are not labels.")),
		},
	}
}

func TestLabelForms(t *testing.T) {
	want := map[string][]LabelForm{
		"session1":  {FormBracket, FormBracket, FormSentenceStart},
		"session2":  {FormParenthesis, FormParenthesis, FormSentenceStart},
		"session3":  {FormTableCell, FormTableCell, FormTableCell},
		"checklist": {FormStray},
		"bold":      {FormBoldLeadIn, FormBoldLeadIn, FormStray, FormSentenceStart},
	}
	for name, blocks := range vocabularyDocs() {
		t.Run(name, func(t *testing.T) {
			r := Extract(blocks, Options{})
			var got []LabelForm
			for _, l := range r.Labels {
				got = append(got, l.Form)
			}
			if len(got) != len(want[name]) {
				t.Fatalf("got %v want %v", got, want[name])
			}
			for i := range got {
				if got[i] != want[name][i] {
					t.Errorf("label %d (%s) form %s, want %s", i, r.Labels[i].Label, got[i], want[name][i])
				}
			}
		})
	}
}

func TestEpistemicLabelsSkipStrays(t *testing.T) {
	r := Extract(vocabularyDocs()["checklist"], Options{})
	if len(r.Labels) != 1 || len(r.EpistemicLabels()) != 0 {
		t.Errorf("labels %v adopted-shape %v", r.Labels, r.EpistemicLabels())
	}
	r = Extract(vocabularyDocs()["session1"], Options{})
	got := r.EpistemicLabels()
	if len(got) != 3 || got[0].Label != "READ" || got[0].Range.StartByte != 101 || got[0].Range.EndByte != 105 {
		t.Errorf("labels %+v", got)
	}
}

func TestGolden(t *testing.T) {
	type labelOut struct {
		Label string    `json:"label"`
		Form  LabelForm `json:"form"`
		Range doc.SourceRange
	}
	type claimOut struct {
		Claim   doc.Claim `json:"claim"`
		Key     string    `json:"key"`
		InSpecu bool      `json:"in_speculation_section"`
	}
	type out struct {
		Claims       []claimOut `json:"claims"`
		Labels       []labelOut `json:"labels"`
		HedgeDensity float64    `json:"hedge_density"`
	}
	blocks := []doc.TextBlock{
		blk(doc.TextHeading, 1, tx("Sensor notes")),
		blk(doc.TextParagraph, 2, tx("The sensor samples at 10 Hz and the driver is "), cd("SensorDriver"), tx(". Maybe it is 0xFF?")),
		blk(doc.TextParagraph, 2, tx("The sensor samples at 20 Hz and the driver is "), cd("SensorDriver"), tx(".")),
		blk(doc.TextListItem, 3, tx("Probably set "), cd("server.port"), tx(" in "), cd("config/app.toml"), tx(" and run "), cd("make test"), tx(" (see GET /api/items, v1.2.3, --verbose).")),
		blk(doc.TextTableCell, 3, tx("[INFERRED]")),
		blk(doc.TextParagraph, 3, tx("The cache is 85% full; nothing else to say.")),
	}
	r := Extract(blocks, Options{SpeculationSections: map[int]bool{3: true}})
	uid := testUID(t)
	var o out
	for _, c := range r.Candidates {
		o.Claims = append(o.Claims, claimOut{Claim: c.Claim, Key: c.Key(uid), InSpecu: c.InSpeculationSection})
	}
	for _, l := range r.Labels {
		o.Labels = append(o.Labels, labelOut{Label: l.Label, Form: l.Form, Range: l.Range})
	}
	o.HedgeDensity = r.HedgeDensity
	golden(t, "extract.golden.json", o)
}
