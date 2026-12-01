// Package contract is the KnowledgeAdapter boundary (APP_DESIGN §10.4, AM1
// §12 S33): the Adapter interface, its Input and Output, and the record types
// the index tables mirror.
//
// An adapter is a pure function of content and metadata. It gets no store,
// network, clock or file access (S27, S33, S14): the caller reads the bytes,
// passes the deadline in ctx and measures parse time itself. Every adapter
// has an id and an integer version that jobs carry (S26); how embedded
// sub-extractors fold into that version is in decisions/m3a-01-adapter-contract.md.
package contract

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// ID names an adapter ("markdown", "agent-instructions", …): lowercase
// letters, digits and hyphens, starting with a letter.
type ID string

// The built-in adapter ids (APP_DESIGN §10.4 adapter table).
const (
	Markdown          ID = "markdown"
	AgentInstructions ID = "agent-instructions"
	ADR               ID = "adr"
	Manifest          ID = "manifest"
	Config            ID = "config"
	Source            ID = "source"
	Tests             ID = "tests"
	CodeComments      ID = "code-comments"
	CommitMessages    ID = "commit-messages"
	OpenAPI           ID = "openapi"
	Mermaid           ID = "mermaid"
)

// BuiltinIDs lists the ids of the §10.4 adapter table, in its order.
func BuiltinIDs() []ID {
	return []ID{Markdown, AgentInstructions, ADR, Manifest, Config, Source, Tests, CodeComments, CommitMessages, OpenAPI, Mermaid}
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Validate reports whether id is well formed.
func (id ID) Validate() error {
	if !idPattern.MatchString(string(id)) {
		return fmt.Errorf("adapter id %q: %w", string(id), doc.ErrInvalid)
	}
	return nil
}

// Ref names a versioned extractor: an adapter ("markdown@3") or a
// sub-extractor ("ts:swift@1", "heuristic@1", "rule:checkable-sentence@1").
type Ref struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// String formats r as "<name>@<version>".
func (r Ref) String() string { return r.Name + "@" + strconv.Itoa(r.Version) }

// Compare orders refs by name, then version.
func (r Ref) Compare(o Ref) int {
	if c := strings.Compare(r.Name, o.Name); c != 0 {
		return c
	}
	return cmp.Compare(r.Version, o.Version)
}

// Validate reports whether r has a name without "@" or spaces and a version of at least 1.
func (r Ref) Validate() error {
	if r.Name == "" || strings.ContainsAny(r.Name, "@ \t\n") || r.Version < 1 {
		return fmt.Errorf("extractor ref %q: %w", r.String(), doc.ErrInvalid)
	}
	return nil
}

// ParseRef parses "<name>@<version>".
func ParseRef(s string) (Ref, error) {
	name, version, ok := strings.CutLast(s, "@")
	if !ok {
		return Ref{}, fmt.Errorf("extractor ref %q has no @version: %w", s, doc.ErrInvalid)
	}
	v, err := strconv.Atoi(version)
	if err != nil {
		return Ref{}, fmt.Errorf("extractor ref %q: %w", s, doc.ErrInvalid)
	}
	r := Ref{Name: name, Version: v}
	if err := r.Validate(); err != nil {
		return Ref{}, err
	}
	return r, nil
}

// SniffLen is how many leading bytes Match sees.
const SniffLen = 4096

// Sniff is the first SniffLen bytes of a content (fewer if it is shorter).
type Sniff []byte

// SniffOf returns the sniff of b, sharing b's memory.
func SniffOf(b []byte) Sniff { return Sniff(b[:min(len(b), SniffLen)]) }

// Adapter extracts knowledge records from one content. Implementations are
// safe for concurrent use and deterministic: the same Input gives a
// byte-identical Output.
type Adapter interface {
	// ID is the adapter's stable id.
	ID() ID
	// Version is bumped whenever the Output for some Input can change;
	// contents extracted by an older version are re-extracted (by content OID).
	Version() int
	// Match reports whether the adapter handles path and how strongly; the
	// highest score wins. It sees only the path and the sniff.
	Match(path core.RepoPath, sniff Sniff) (score int, ok bool)
	// Extract returns the records of in. It honours ctx's deadline (a
	// cancelled or expired ctx yields a partial result or ctx.Err()) and
	// bounds its work by the input size.
	Extract(ctx context.Context, in Input) (Output, error)
}

// Input is everything an adapter may know about a content.
type Input struct {
	Path       core.RepoPath   `json:"path"`
	ContentOID core.ContentOID `json:"content_oid"`
	// Bytes are the original bytes; adapters never modify them.
	Bytes []byte `json:"bytes"`
	Sniff Sniff  `json:"sniff"`
	// Context is nil when the caller has no snapshot or app metadata.
	Context *Context `json:"context"`
}

// Context is optional metadata from the snapshot and the app.
type Context struct {
	// Files is the snapshot's file list sorted by RepoPath.Compare, or nil
	// when unknown (adapters then skip tree-dependent work).
	Files       []core.RepoPath `json:"files"`
	Conventions Conventions     `json:"conventions"`
	// Commit is set only for the virtual commit-messages adapter.
	Commit *CommitMeta `json:"commit"`
}

// Conventions is the per-tool data of AgentConventions.json (APP_DESIGN §4.5.10).
type Conventions struct {
	InstructionFiles []InstructionFileConvention `json:"instruction_files"`
}

// InstructionFileConvention says that files matching Glob are instructions for Agent.
type InstructionFileConvention struct {
	// Agent is the tool id ("claude-code", "cursor", "*" for all).
	Agent string `json:"agent"`
	// Glob is a repo-relative pattern with ** for any depth ("**/CLAUDE.md").
	Glob string `json:"glob"`
	// Imports is set when the tool resolves @path imports.
	Imports bool `json:"imports"`
}

// CommitMeta describes one commit for the commit-messages adapter.
type CommitMeta struct {
	OID     core.ObjectID   `json:"oid"`
	Parents []core.ObjectID `json:"parents"`
	// Message is the full message; Trailers its parsed trailers in order.
	Message  string    `json:"message"`
	Trailers []Trailer `json:"trailers"`
	// AuthoredAt and CommittedAt come from the commit object (UTC), never a clock.
	AuthoredAt  time.Time `json:"authored_at"`
	CommittedAt time.Time `json:"committed_at"`
}

// Trailer is one "Key: value" commit trailer.
type Trailer struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
