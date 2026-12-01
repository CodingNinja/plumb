package lists

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/core/attribution"
)

// The Weather case (ac-03): a paragraph that describes the document, or a source of truth outside the system's
// folders and not named for it, is "not sure" with a plain reason; a real overview is quoted.
func TestSystemSureNotSureInsteadOfWrongGuess(t *testing.T) {
	weather := sureSystem{key: "weather", title: "Weather", roots: []string{"services/weather"}}
	overview := sureDoc{uid: "d1", path: "services/weather/README.md", intent: "readme"}

	if ok, note := decideSummary(weather, overview, "This document lists the data sources the service reads."); ok || !strings.Contains(note, "describes the document, not Weather") {
		t.Errorf("a paragraph about the document must not be quoted: ok=%v note=%q", ok, note)
	}
	if ok, note := decideSummary(weather, overview, "Weather turns raw station readings into a forecast for each city."); !ok {
		t.Errorf("a paragraph that describes the system must be quoted, got note %q", note)
	}

	outside := sureDoc{uid: "d2", path: "docs/data-sources.md", intent: "readme"}
	dec := decideSource(weather, outside, -1)
	if dec.Verdict != attribution.NotSure || !strings.Contains(notSureSource(weather, outside, dec), "outside Weather's folders") {
		t.Errorf("a source of truth outside the folders and not named for it must be not sure: %+v", dec)
	}
	if ok, _ := decideSummary(weather, outside, "Weather turns raw station readings into a forecast."); ok {
		t.Error("no summary may be quoted from a document that isn't about the system")
	}
	if dec := decideSource(weather, overview, -1); dec.Verdict != attribution.Show {
		t.Errorf("a document under the system's folder is shown: %+v", dec)
	}
}
