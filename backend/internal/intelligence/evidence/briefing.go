package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/intelligence"
)

// BriefingQuestion is the question the Today briefing narrative answers (answer.cite, mode briefing).
const BriefingQuestion = "What should someone opening this repository know first?"

// Briefing is answer.cite's input for the Today briefing narrative paragraph: one plain fact per line of the
// deterministic briefing (index.briefings, stage deterministic), Ref "briefing:<field>#<n>", Hash the sha256 of the
// briefing JSON. The narrative may only restate these facts; uncited sentences are dropped by the validator. The
// subject is ("briefing", subjectID). ok is false when the JSON is not a briefing or
// it holds no facts.
func Briefing(repoID, subjectID string, briefingJSON []byte) (in *intelligence.Input, ok bool) {
	var b briefing.Briefing
	if err := json.Unmarshal(briefingJSON, &b); err != nil {
		return nil, false
	}
	spec, _ := intelligence.Lookup(intelligence.TaskAnswerCite)
	sum := sha256.Sum256(briefingJSON)
	hash := hex.EncodeToString(sum[:])
	in = &intelligence.Input{Task: intelligence.TaskAnswerCite, RepoID: repoID, Subject: intelligence.Subject{Kind: "briefing", ID: subjectID}}
	in.Payload, _ = json.Marshal(intelligence.AnswerPayload{Mode: intelligence.AnswerBriefing, Question: BriefingQuestion})
	add := func(field string, n int, text string) {
		if text = strings.TrimSpace(text); text != "" && len(in.Evidence) < spec.MaxEvidence {
			in.Evidence = append(in.Evidence, intelligence.Evidence{Ref: fmt.Sprintf("briefing:%s#%d", field, n), Hash: hash, Text: clip(text)})
		}
	}
	list := func(field, lead string, items []string) {
		for i, s := range items {
			add(field, i, lead+s)
		}
	}
	if b.DocCount > 0 {
		add("doc_count", 0, "The repository has "+count(b.DocCount, "document")+".")
	}
	for i, l := range b.Languages {
		add("languages", i, "Written in "+l.Name+": "+count(l.Files, "file")+".")
	}
	for i, c := range b.Intents {
		add("doc_inventory", i, "Documents of kind "+c.Intent+": "+strconv.Itoa(c.Docs)+".")
	}
	list("read_first", "Read first: ", b.ReadFirst)
	list("entry_points", "Entry point: ", b.Entries)
	list("manifests", "Build or package file: ", b.Manifests)
	list("structure", "Top-level folder: ", b.Structure)
	for i, s := range b.Systems {
		t := "System " + s.Root + ": " + count(s.SourceFiles, "source file") + "."
		if s.CanonicalDoc != "" {
			t = "System " + s.Root + ": " + count(s.SourceFiles, "source file") + ", described in " + s.CanonicalDoc + "."
		}
		add("systems", i, t)
	}
	list("decisions", "Active decision: ", b.Decisions)
	list("active_work", "Work in progress: ", b.Active)
	list("most_linked", "Most linked document: ", b.MostLinked)
	list("thin_spots", "Code with little documentation: ", b.Thin)
	list("probably_abandoned", "Probably abandoned: ", b.Abandoned)
	for i, a := range b.Agents {
		if a.Problems > 0 {
			add("agent_files", i, "Agent instructions "+a.Path+": "+count(a.Problems, "problem")+".")
		} else {
			add("agent_files", i, "Agent instructions: "+a.Path)
		}
	}
	return in, len(in.Evidence) > 0
}

// count is "1 file" / "2 files".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}
