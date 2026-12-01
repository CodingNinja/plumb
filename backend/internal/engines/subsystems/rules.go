package subsystems

// The §10.10 thresholds, one constant each.
const (
	// MinFiles is the fewest source files a directory needs to be a subsystem.
	MinFiles = 6
	// MinShare and MaxShare bound a directory's share of the repository's source files (1% to 40%); a larger
	// directory is split into its children.
	MinShare = 0.01
	MaxShare = 0.40
	// StopCoverage ends the directory segmentation once the subsystems and modules hold this share of the source
	// files; the rest is "Other".
	StopCoverage = 0.80
	// MemberShare is the least share of a document's reference weight a subsystem needs for the document to be its
	// member; a document below it in every subsystem is cross-cutting.
	MemberShare = 0.25
	// MaxOtherRoots caps the root paths of the "Other" subsystem.
	MaxOtherRoots = 100
)

// The reference weights (§10.10 (3)).
const (
	WeightLink    = 1.0
	WeightPath    = 0.8
	WeightSymbol  = 0.6
	WeightHeading = 0.3
	WeightInside  = 1.0
)

// The derivation rules, in subsystems.derivation.
const (
	RuleModule    = "subsystems.module@1"
	RuleDirectory = "subsystems.directory@1"
	RuleOther     = "subsystems.other@1"
	// RuleDeclared is a folder the documents name as a part of the project (a layout block, or files mentioned
	// under it): planned until it has files (report WP8).
	RuleDeclared = "subsystems.declared@1"
	// OverrideReasonPrefix starts a derivation reason that records an applied human override.
	OverrideReasonPrefix = "override "
)

// The subsystem statuses Derive sets (subsystems.status).
const (
	StatusImplemented = "implemented"
	StatusPlanned     = "planned"
)

// MinMentionDocs is the fewest documents that must name files under a folder for it to be declared without a
// layout block.
const MinMentionDocs = 2

// SkipPlanned are the folder names that are never a declared system: documents, tests, data, build output and
// vendored code are named in layouts but are not parts of the product.
var SkipPlanned = map[string]bool{
	"docs": true, "doc": true, "documentation": true, "test": true, "tests": true, "fixtures": true, "data": true,
	"tmp": true, "temp": true, "build": true, "dist": true, "out": true, "target": true, "logs": true, "log": true,
	"assets": true, "static": true, "public": true, "vendor": true, "node_modules": true,
}

// OtherKey is the key of the remainder subsystem.
const OtherKey = "other"

// Containers are the directory names that are expanded instead of being a subsystem themselves.
var Containers = map[string]bool{
	"src": true, "Sources": true, "lib": true, "packages": true, "apps": true, "internal": true, "pkg": true,
	"modules": true, "services": true, "components": true,
}

// The reference kinds.
const (
	RefLink    = "link"
	RefPath    = "path"
	RefSymbol  = "symbol"
	RefHeading = "heading" // Target is the heading or title token
)

// The member tiers.
const (
	TierDirect     = "direct"
	TierStructural = "structural"
)
