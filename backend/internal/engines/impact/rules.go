package impact

import "plumb.app/backend/internal/engines/engine"

// RuleID is the rule id of the simulation (S26: engine and rule versions).
const RuleID = "impact.simulate@1"

// The named thresholds of §10.11.
const (
	// ScoreFloor is the lowest score a node keeps; a path whose score falls below it is dropped.
	ScoreFloor = 0.15
	// DocHopDecay multiplies the score of a hop from a document to a document.
	DocHopDecay = 0.6
	// DefaultMaxDocHops is how many document-to-document hops a path may have.
	DefaultMaxDocHops = 2
	// floorEpsilon absorbs float rounding at the floor (0.25 * 0.6 must keep).
	floorEpsilon = 1e-9
)

// followed lists the edge types impact propagates over (reverse direction).
var followed = map[engine.EdgeType]bool{
	engine.EdgeReferences: true, engine.EdgeDocuments: true, engine.EdgeDescribes: true, engine.EdgeMentions: true,
	engine.EdgeInstructs: true, engine.EdgeMemberOf: true, engine.EdgeDependsOn: true,
}

// intentSensitivity is how much a change matters to a document of the intent; an unlisted intent counts 1.0.
var intentSensitivity = map[string]float64{
	"agent_instructions": 1.3,
	"api_reference":      1.2,
	"specification":      1.2,
	"architecture":       1.1,
	"guide":              1.0,
	"guide_setup":        1.0,
	"plan":               0.6,
	"changelog":          0.2,
	"session_notes":      0.2,
}

// Sensitivity returns the intent sensitivity factor of intent.
func Sensitivity(intent string) float64 {
	if s, ok := intentSensitivity[intent]; ok {
		return s
	}
	return 1.0
}

// Rules is the catalogue of the package's rules.
func Rules() []string { return []string{RuleID} }
