// Package harness is the engine eval harness (spec 11.12, 15.4): it runs a fixture repository through the derive
// pipeline cold (m4env), scores the findings against expectations.json per rule (precision, recall, mismatches),
// checks negatives and fix-prompt byte offsets, and logs a per-rule table. M4 and M5 share it.
package harness
