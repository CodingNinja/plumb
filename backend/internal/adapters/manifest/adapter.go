// Package manifest is the "manifest" knowledge adapter (APP_DESIGN §10.4): it
// reads the build and toolchain files of a repository (package.json, lock
// files, version pins, Makefile, justfile, Dockerfile, Package.swift,
// Cargo.toml, go.mod, pyproject.toml, requirements*.txt, Gemfile, Gradle and
// CMake files) and emits typed facts (package manager, toolchain versions,
// engines, scripts, make and just targets, Docker base images, Swift tools
// version), dependency entities, script and make-target symbols, and the
// module roots that §10.10 derives subsystems from. Nothing is executed:
// every format is read by pattern. Decisions in decisions/m3a-20-manifest-adapter.md.
package manifest

import (
	"bytes"
	"context"
	"path"
	"regexp"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
)

// Version is bumped whenever the Output for some Input can change.
const Version = 1

// MatchScore is the Match score of a manifest file. It outbids the markdown
// (10) and source (20) adapters and the config adapter's generic patterns.
const MatchScore = 60

// Adapter is the manifest adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Manifest.
func (Adapter) ID() contract.ID { return contract.Manifest }

// Version returns Version.
func (Adapter) Version() int { return Version }

// format is one manifest file format; its rule id is "manifest.<name>@1".
type format struct {
	name  string
	parse func(c *collector)
}

var requirementsName = regexp.MustCompile(`^requirements[-_.a-zA-Z0-9]*\.txt$`)

// formatOf returns the format of the file called base, or false.
func formatOf(base string) (format, bool) {
	switch base {
	case "package.json":
		return format{"package-json", parsePackageJSON}, true
	case "pnpm-lock.yaml":
		return format{"pnpm-lock", parsePnpmLock}, true
	case "yarn.lock":
		return format{"yarn-lock", lockfile("yarn")}, true
	case "package-lock.json":
		return format{"package-lock", lockfile("npm")}, true
	case "bun.lockb", "bun.lock":
		return format{"bun-lockb", lockfile("bun")}, true
	case ".nvmrc":
		return format{"nvmrc", versionPin("node.version")}, true
	case ".node-version":
		return format{"node-version", versionPin("node.version")}, true
	case ".python-version":
		return format{"python-version", versionPin("python.version")}, true
	case ".tool-versions":
		return format{"tool-versions", parseToolVersions}, true
	case "Gemfile":
		return format{"gemfile", parseGemfile}, true
	case "pyproject.toml":
		return format{"pyproject", parsePyproject}, true
	case "Cargo.toml":
		return format{"cargo", parseCargo}, true
	case "go.mod":
		return format{"go-mod", parseGoMod}, true
	case "Package.swift":
		return format{"package-swift", parsePackageSwift}, true
	case "Makefile", "makefile", "GNUmakefile":
		return format{"makefile", parseMakefile}, true
	case "justfile", "Justfile", ".justfile":
		return format{"justfile", parseJustfile}, true
	case "Dockerfile":
		return format{"dockerfile", parseDockerfile}, true
	case "build.gradle", "build.gradle.kts":
		return format{"gradle", parseGradle}, true
	case "CMakeLists.txt":
		return format{"cmake", parseCMake}, true
	}
	switch {
	case requirementsName.MatchString(base):
		return format{"requirements", parseRequirements}, true
	case strings.HasPrefix(base, "Dockerfile."):
		return format{"dockerfile", parseDockerfile}, true
	}
	return format{}, false
}

// Match claims the manifest files of the §10.4 row, by base name.
func (Adapter) Match(p core.RepoPath, _ contract.Sniff) (int, bool) {
	if _, ok := formatOf(p.Base()); ok {
		return MatchScore, true
	}
	return 0, false
}

// Diagnostic records something the adapter saw and did not turn into a
// record: a fact that conflicts with an earlier one in the same file (the
// first is kept), a duplicate dependency, or a file that could not be read.
type Diagnostic struct {
	// Kind is "fact_conflict", "duplicate_entity" or "parse_error".
	Kind string `json:"kind"`
	// Key is the fact or entity key; empty for a parse error.
	Key string `json:"key"`
	// Value is the dropped value.
	Value string `json:"value"`
	// Kept is the value that was kept.
	Kept string `json:"kept"`
	// Line is the 1-based line of the dropped record.
	Line    int    `json:"line"`
	RuleID  string `json:"rule_id"`
	Message string `json:"message"`
}

// Result is an Output with the diagnostics of the read.
type Result struct {
	Output      contract.Output `json:"output"`
	Diagnostics []Diagnostic    `json:"diagnostics"`
}

// Extract reads one manifest file and returns its Output; use Read to get the
// diagnostics too.
func (a Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	r, err := a.Read(ctx, in)
	return r.Output, err
}

// Read reads one manifest file. A file that cannot be parsed is not an error:
// the Result has a parse_error diagnostic and the records read before it.
func (Adapter) Read(ctx context.Context, in contract.Input) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	n := text.Normalise(in.Bytes)
	out := emptyOutput(in, n)
	f, ok := formatOf(in.Path.Base())
	if !ok {
		return Result{Output: out, Diagnostics: []Diagnostic{}}, nil
	}
	c := newCollector(in.Path, n, &out, "manifest."+f.name+"@1")
	f.parse(c)
	return Result{Output: out, Diagnostics: c.diags}, nil
}

func emptyOutput(in contract.Input, n *text.Normalised) contract.Output {
	return contract.Output{
		Content: contract.Content{
			ByteSize:    len(in.Bytes),
			LineCount:   n.Map.LineCount(),
			WordCount:   len(bytes.Fields(n.Text)),
			Title:       strings.TrimSuffix(in.Path.Base(), path.Ext(in.Path.Base())),
			TitleSource: doc.TitleFromFilename,
			Encoding:    n.Encoding,
			LineEndings: n.LineEndings,
			ParseStatus: doc.ParseComplete,
		},
		Sections:    []contract.SectionRecord{},
		Links:       []contract.LinkRecord{},
		Symbols:     []contract.SymbolRecord{},
		Entities:    []contract.EntityRecord{},
		Claims:      []contract.ClaimCandidate{},
		Directives:  []contract.DirectiveRecord{},
		Decisions:   []contract.DecisionRecord{},
		Ideas:       []contract.IdeaRecord{},
		Facts:       []contract.Fact{},
		Edges:       []contract.Edge{},
		IntentHints: []contract.IntentHint{},
		Extractors:  []contract.Ref{},
	}
}
