package reader

import (
	"slices"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's decisions and ideas (b2-29): hand-written for the telltale repository so the Decisions and Ideas screens
// show every state and element they have (every status and source, options, assumptions, a replaced and a replacing
// decision, tripwires with and without a match, ideas with reasoning, why not, revisit condition and related code).
// Sources are the world's own documents where one fits, so "Open source" opens a real document; the system keys are
// the demo systems' (systems.go), whose pages list the same decisions and ideas.

type demoDecision struct {
	row         gen.DecisionRow
	daysAgo     int // decided this many days before the world's as-of date; 0 for unknown
	options     []gen.DecisionOptionRow
	assumptions []gen.DecisionAssumption
	tripwires   []gen.DecisionTripwire
}

type demoIdea struct {
	row gen.IdeaRow
}

func demoDecisions() []demoDecision {
	return []demoDecision{
		{
			row: gen.DecisionRow{Key: "poll-at-10-hz", Title: "Poll the trim sensor at 10 Hz, not on events", Status: "accepted", SourceKind: "doc_section", Basis: gen.BasisInferred,
				Question: "How should we get the trim position?", SourcePath: "TRIM_ARCHITECTURE.md", SourceLine: 58, Subsystem: "engine-trim",
				Context:      "The helm display needs a fresh trim position, and the sensor bus has no documented way to push changes.",
				Decision:     "Poll the trim sensor ten times a second and broadcast the latest position on CAN.",
				Consequences: "Bus traffic is steady whether or not the trim moves. Latency is at most 100 ms.",
				Rationale:    "Hardware support for subscriptions has not been established."},
			daysAgo: 258,
			options: []gen.DecisionOptionRow{
				{Title: "Periodic polling", Outcome: "chosen", Pros: "Simple and predictable.", Cons: "Steady bus traffic.", Reason: "It works with every sensor revision."},
				{Title: "Event subscriptions", Outcome: "deferred", Reason: "Hardware support for subscriptions is not established."},
				{Title: "Hybrid: poll slowly, subscribe when possible", Outcome: "rejected", Cons: "Two code paths to keep in step.", Reason: "More moving parts than the gain is worth."},
			},
			assumptions: []gen.DecisionAssumption{
				{Text: "The sensor firmware has no subscription support.", State: "changed"},
				{Text: "A 100 ms delay is fine for the helm display.", State: "holds"},
			},
			tripwires: []gen.DecisionTripwire{
				{ID: "tw-poll-1", Kind: "keyword", Pattern: "subscribe(", Enabled: true, HitCount: 2, Hits: []gen.TripwireHit{
					{Path: "docs/can/bring-up-notes.md", Line: 31, Source: "doc", Excerpt: "the sensor answered subscribe() with a status frame"},
					{Path: "docs/trim-tuning-notes.md", Line: 12, Source: "doc", Excerpt: "try subscribe() before raising the poll rate"},
				}},
				{ID: "tw-poll-2", Kind: "path_glob", Pattern: "src/trim/events/**", Enabled: true, Hits: []gen.TripwireHit{}},
			},
		},
		{
			row: gen.DecisionRow{Key: "event-subscriptions", Title: "Subscribe to trim events", Status: "rejected", SourceKind: "doc_section", Basis: gen.BasisInferred,
				Question: "Should the trim sensor push its changes?", SourcePath: "TRIM_ARCHITECTURE.md", SourceLine: 71, Subsystem: "engine-trim",
				Decision:  "Do not use event subscriptions for trim position for now.",
				Rationale: "Hardware support for subscriptions has not been established."},
			daysAgo: 258,
			options: []gen.DecisionOptionRow{{Title: "Event subscriptions", Outcome: "rejected", Reason: "No evidence the sensor supports them."}},
			tripwires: []gen.DecisionTripwire{
				{ID: "tw-event-1", Kind: "package", Pattern: "can-subscribe", Enabled: true, Hits: []gen.TripwireHit{}},
			},
		},
		{
			row: gen.DecisionRow{Key: "use-smartcraft-trim-messages", Title: "Use SmartCraft trim position messages", Status: "accepted", SourceKind: "adr", Basis: gen.BasisObserved,
				SourcePath: "TRIM_ARCHITECTURE.md", SourceLine: 22, Subsystem: "engine-trim",
				Decision: "Read trim position from the SmartCraft messages the engine already sends.", Rationale: "No extra wiring and the same data the engine's own display uses."},
			daysAgo: 301,
		},
		{
			row: gen.DecisionRow{Key: "keep-control-independent-of-gateway", Title: "Keep trim control independent of the gateway", Status: "accepted", SourceKind: "commit_trailer", Basis: gen.BasisObserved,
				DecidedCommit: "9e1f4c2", Subsystem: "engine-trim",
				Decision: "Trim control must keep working when the CAN gateway is down.", Rationale: "A gateway fault must never leave the drive unmovable."},
			daysAgo: 224,
		},
		{
			row: gen.DecisionRow{Key: "trim-curve-per-hull", Title: "Possible decision: one trim curve per hull", Status: "proposed", SourceKind: "ai_extracted", Basis: gen.BasisHypothesis,
				SourcePath: "docs/trim-tuning-notes.md", SourceLine: 40, Subsystem: "engine-trim",
				Decision: "Use a separate trim curve for each hull type."},
			daysAgo: 12,
		},
		{
			row: gen.DecisionRow{Key: "store-trip-logs-as-flat-files", Title: "Store trip logs as flat files", Status: "superseded", SourceKind: "adr", Basis: gen.BasisObserved,
				SourcePath: "docs/decisions/0001-store-trip-logs-as-flat-files.md", SourceLine: 1, SupersededBy: "store-trip-logs-in-sqlite",
				Decision: "Write each trip as a CSV file.", Rationale: "It was the quickest thing that worked."},
			daysAgo: 410,
		},
		{
			row: gen.DecisionRow{Key: "store-trip-logs-in-sqlite", Title: "Store trip logs in SQLite", Status: "accepted", SourceKind: "adr", Basis: gen.BasisObserved,
				Question: "Where do trip logs live?", SourcePath: "docs/decisions/0004-store-trip-logs-in-sqlite.md", SourceLine: 1,
				Context:      "Replaying a trip from many CSV files was slow and could not be searched.",
				Decision:     "Keep trip logs in one SQLite database on the device.",
				Consequences: "Old CSV files are imported once. Backups copy one file.",
				Rationale:    "One file, an index, and no server to run on a boat."},
			daysAgo: 190,
			options: []gen.DecisionOptionRow{
				{Title: "SQLite", Outcome: "chosen", Pros: "One file, indexed, no server.", Reason: "Fits a device with no network."},
				{Title: "Flat files", Outcome: "rejected", Cons: "No index; replay was slow.", Reason: "It was the problem."},
				{Title: "PostgreSQL", Outcome: "rejected", Cons: "A server on every boat.", Reason: "Too heavy for the device."},
			},
			assumptions: []gen.DecisionAssumption{{Text: "A trip log stays under 2 GB.", State: "holds"}},
		},
		{
			row: gen.DecisionRow{Key: "use-postgres-for-the-fleet-dashboard", Title: "Use Postgres for the fleet dashboard", Status: "accepted", SourceKind: "adr", Basis: gen.BasisObserved,
				SourcePath: "docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md", SourceLine: 1, Subsystem: "dashboard",
				Decision: "The fleet dashboard keeps its data in Postgres.", Rationale: "Many boats write to it at once."},
			daysAgo: 96,
		},
		{
			row: gen.DecisionRow{Key: "use-redis-for-rate-limiting", Title: "Use Redis for rate limiting", Status: "rejected", SourceKind: "adr", Basis: gen.BasisObserved,
				Question: "What counts requests to the dashboard API?", SourcePath: "docs/decisions/0007-use-redis-for-rate-limiting.md", SourceLine: 1, Subsystem: "dashboard",
				Decision:  "Do not add Redis for rate limiting.",
				Rationale: "A counter in Postgres is enough at this size, and Redis would be one more thing to run."},
			daysAgo: 150,
			options: []gen.DecisionOptionRow{
				{Title: "Redis", Outcome: "rejected", Cons: "Another service to run and back up.", Reason: "Not needed at this size."},
				{Title: "A counter in Postgres", Outcome: "chosen", Pros: "Nothing new to run."},
			},
			tripwires: []gen.DecisionTripwire{
				{ID: "tw-redis-1", Kind: "package", Pattern: "ioredis", Enabled: true, HitCount: 1, Hits: []gen.TripwireHit{
					{Path: "docs/vendor-evaluation.md", Line: 27, Source: "doc", Excerpt: "ioredis would give us sliding windows for free"},
				}},
				{ID: "tw-redis-2", Kind: "keyword", Pattern: "redis", Enabled: false, Hits: []gen.TripwireHit{}},
			},
		},
		{
			row: gen.DecisionRow{Key: "drop-unknown-can-frames", Title: "Drop CAN frames the decoder does not understand", Status: "accepted", SourceKind: "code_comment", Basis: gen.BasisInferred,
				SourcePath: "docs/can/error-handling.md", SourceLine: 18, Subsystem: "can-decoder",
				Decision: "Frames with an unknown id are counted and dropped, not logged one by one."},
			daysAgo: 70,
		},
		{
			row: gen.DecisionRow{Key: "decoder-timeouts-in-config", Title: "Move decoder timeouts into the config file", Status: "deferred", SourceKind: "doc_section", Basis: gen.BasisInferred,
				SourcePath: "docs/can-decoder-timeouts.md", SourceLine: 9, Subsystem: "can-decoder",
				Decision: "Make the timeouts configurable, after the next release.", Rationale: "Not needed for the first boats."},
			daysAgo: 45,
		},
		{
			row: gen.DecisionRow{Key: "yaml-for-configuration", Title: "Keep configuration in YAML", Status: "reverted", SourceKind: "commit_pattern", Basis: gen.BasisInferred,
				DecidedCommit: "c41d0aa", Subsystem: "config",
				Decision: "Configuration lives in config/telltale.yaml."},
			daysAgo: 130,
		},
		{
			row: gen.DecisionRow{Key: "calibration-before-first-trip", Title: "Calibrate trim before the first trip", Status: "unknown", SourceKind: "doc_section", Basis: gen.BasisInferred,
				SourcePath: "docs/calibration-guide.md", SourceLine: 14},
		},
	}
}

func demoIdeas() []demoIdea {
	return []demoIdea{
		{gen.IdeaRow{Key: "can-event-subscriptions", Title: "CAN event subscriptions", Status: "deferred", Basis: gen.BasisObserved, Extractor: "rule:madr-options@1",
			Summary: "Let the trim sensor push position changes instead of polling it.", SourcePath: "TRIM_ARCHITECTURE.md", SourceLine: 71,
			Reasoning: "Subscribing would cut bus traffic when the trim is still.", WhyNot: "Hardware support for subscriptions is not established.",
			RevisitWhen: "Hardware captures show the sensor answering a subscription request.", RelatedDecision: "poll-at-10-hz", Subsystem: "engine-trim",
			RelatedPaths: []string{"src/trim/trim_control.cpp", "Sources/EngineTrim/TrimSensorBus.swift"}}},
		{gen.IdeaRow{Key: "trim-presets-per-hull", Title: "Trim presets per hull", Status: "deferred", Basis: gen.BasisObserved, Extractor: "rule:todo-comment@1",
			SourcePath: "src/trim/trim_control.cpp", SourceLine: 118, Reasoning: "Different hulls want different trim curves.", WhyNot: "Only one hull is supported today.",
			RevisitWhen: "A second hull type ships.", Subsystem: "engine-trim"}},
		{gen.IdeaRow{Key: "adaptive-trim-curves", Title: "Adapt the trim curve to speed", Status: "exploring", Basis: gen.BasisInferred, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/trim-tuning-notes.md", SourceLine: 63, Reasoning: "A fixed curve wastes fuel at cruising speed.", Subsystem: "engine-trim",
			RelatedPaths: []string{"Sources/EngineTrim/TrimGovernor.swift"}}},
		{gen.IdeaRow{Key: "is-calibration-persisted", Title: "Is the position calibration persisted across restarts?", Status: "open_question", Basis: gen.BasisObserved, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/calibration-guide.md", SourceLine: 33, Subsystem: "engine-trim"}},
		{gen.IdeaRow{Key: "multiple-engines", Title: "Are boats with two engines supported?", Status: "open_question", Basis: gen.BasisObserved, Extractor: "rule:alternatives-section@1",
			SourcePath: "TRIM_ARCHITECTURE.md", SourceLine: 104, Subsystem: "engine-trim"}},
		{gen.IdeaRow{Key: "calibration-wizard", Title: "A guided calibration on the helm display", Status: "proposed", Basis: gen.BasisObserved, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/calibration-guide.md", SourceLine: 60, Reasoning: "Calibration today needs a laptop.", Subsystem: "trim-calibration"}},
		{gen.IdeaRow{Key: "packet-decoder-v2", Title: "Packet decoder v2", Status: "implemented", Basis: gen.BasisObserved, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/can/frame-layout.md", SourceLine: 77, Reasoning: "The first decoder copied every frame twice.", Subsystem: "can-decoder",
			RelatedPaths: []string{"src/trim/trim_control.cpp"}}},
		{gen.IdeaRow{Key: "postgres-for-trip-logs", Title: "PostgreSQL for trip logs", Status: "rejected", Basis: gen.BasisObserved, Extractor: "rule:madr-options@1",
			SourcePath: "docs/decisions/0004-store-trip-logs-in-sqlite.md", SourceLine: 31, Reasoning: "Would allow queries across boats.",
			WhyNot: "A server on every boat is too heavy for the device.", RelatedDecision: "store-trip-logs-in-sqlite"}},
		{gen.IdeaRow{Key: "redis-rate-limiter", Title: "Redis rate limiter", Status: "rejected", Basis: gen.BasisObserved, Extractor: "rule:madr-options@1",
			SourcePath: "docs/decisions/0007-use-redis-for-rate-limiting.md", SourceLine: 24, Reasoning: "Sliding windows come ready-made.",
			WhyNot: "Not needed at this size, and one more service to run.", RevisitWhen: "The dashboard serves more than a few hundred boats.",
			RelatedDecision: "use-redis-for-rate-limiting", Subsystem: "dashboard"}},
		{gen.IdeaRow{Key: "ble-mesh-relay", Title: "BLE mesh relay between boats", Status: "abandoned", Basis: gen.BasisInferred, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/design-notes/sensors-layered-logbook.md", SourceLine: 12, Summary: "No activity for more than 90 days and nothing links to it."}},
		{gen.IdeaRow{Key: "telemetry-processing-service", Title: "A telemetry processing service", Status: "proposed", Basis: gen.BasisObserved, Extractor: "rule:alternatives-section@1",
			SourcePath: "docs/telemetry-pipeline.md", SourceLine: 45, Reasoning: "Move decoding off the boat."}},
		{gen.IdeaRow{Key: "cache-decoded-frames", Title: "Possible idea: cache decoded frames", Status: "proposed", Basis: gen.BasisHypothesis, Extractor: "ai:ideas.extract@1",
			SourcePath: "docs/can/error-handling.md", SourceLine: 40, Subsystem: "can-decoder"}},
	}
}

// demoDecisionsOf returns the demo decisions of repository r, resolved against the world; nil for other repositories.
func (a *Area) demoDecisionsOf(r *world.Repo) []demoDecision {
	if r.Name != demoSystemsRepo {
		return nil
	}
	asOf := a.w.Manifest.AsOf
	titles := map[string]string{}
	all := demoDecisions()
	for _, d := range all {
		titles[d.row.Key] = d.row.Title
	}
	systems := a.systemTitles(r)
	for i := range all {
		d := &all[i]
		if d.daysAgo > 0 {
			d.row.DecidedAt = asOf.Add(-time.Duration(d.daysAgo) * 24 * time.Hour).UTC()
		}
		if doc := a.docAt(r.ID, d.row.SourcePath); doc != nil {
			d.row.SourceDocUID = doc.ID
		}
		d.row.SubsystemTitle = systems[d.row.Subsystem]
	}
	return all
}

// demoIdeasOf is demoDecisionsOf for ideas.
func (a *Area) demoIdeasOf(r *world.Repo) []demoIdea {
	if r.Name != demoSystemsRepo {
		return nil
	}
	titles := map[string]string{}
	for _, d := range demoDecisions() {
		titles[d.row.Key] = d.row.Title
	}
	systems := a.systemTitles(r)
	all := demoIdeas()
	for i := range all {
		row := &all[i].row
		if doc := a.docAt(r.ID, row.SourcePath); doc != nil {
			row.SourceDocUID = doc.ID
		}
		row.SubsystemTitle = systems[row.Subsystem]
		row.RelatedDecisionTitle = titles[row.RelatedDecision]
	}
	return all
}

// systemTitles maps the demo systems' keys to their titles.
func (a *Area) systemTitles(r *world.Repo) map[string]string {
	out := map[string]string{}
	for _, s := range a.demoSystemsOf(r) {
		out[s.row.Key] = s.row.Title
	}
	return out
}

// statusIn is true when statuses is empty or names status.
func statusIn(statuses []string, status string) bool {
	return len(statuses) == 0 || slices.Contains(statuses, status)
}
