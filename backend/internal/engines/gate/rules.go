package gate

import (
	"path"
	"strings"
)

// RuleID is the rule id of the gate (S26: engine and rule versions).
const RuleID = "agent.source_without_docs@1"

// The named thresholds of §10.11.
const (
	// WarnMinSource is the number of changed source files from which an unupdated impacted doc warns.
	WarnMinSource = 5
	// InfoMinSource is the number of changed source files from which a change without any doc change gives info.
	InfoMinSource = 15
)

// GatingIntents are the document intents whose impact counts.
var GatingIntents = map[string]bool{
	"architecture": true, "specification": true, "guide_setup": true,
	"api_reference": true, "readme": true, "agent_instructions": true,
}

// GatingLifecycles are the lifecycles whose impact counts. The empty lifecycle counts as active.
var GatingLifecycles = map[string]bool{"active": true, "needs_review": true, "": true}

var lockfiles = map[string]bool{
	"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "go.sum": true, "cargo.lock": true,
	"gemfile.lock": true, "poetry.lock": true, "pipfile.lock": true, "composer.lock": true, "package.resolved": true,
	"podfile.lock": true, "gradle.lockfile": true, "uv.lock": true, "flake.lock": true, "bun.lockb": true,
}

// IsLockfile reports whether p names a dependency lockfile, which never counts as source.
func IsLockfile(p string) bool {
	base := strings.ToLower(path.Base(p))
	return lockfiles[base] || strings.HasSuffix(base, ".lock")
}

// Rules lists the rule ids of the package, for the catalogue.
func Rules() []string { return []string{RuleID} }
