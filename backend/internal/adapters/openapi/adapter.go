// Package openapi is the "openapi" knowledge adapter (APP_DESIGN §10.4): for
// a YAML or JSON file with a top-level "openapi:" or "swagger:" key it emits
// one api_op entity per operation (key = operationId, else "METHOD route"),
// an endpoint symbol for it, and a type symbol per schema name. It outranks
// the config adapter for the same file, and a file that turns out not to be an
// OpenAPI document is read as config. Decisions are in
// decisions/m3a-19-openapi-operations.md.
package openapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"

	"plumb.app/backend/internal/adapters/config"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
	srccontract "plumb.app/backend/internal/source/contract"
)

// Version is bumped whenever the Output for some Input can change; the config
// adapter's tree reader is folded into it.
const Version = 1

// MatchScore is the Match score of an OpenAPI file: it outranks config.
const MatchScore = config.MatchScore + 10

// RuleOperation is the rule id of the api_op entities.
const RuleOperation = "rule:openapi-operation@1"

// methods are the operation keys of a path item, in OpenAPI's order.
var methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// maxDepth reaches "paths" > route > method > operationId.
const maxDepth = 4

// topLevel finds a top-level openapi/swagger key in a sniff: a YAML key at
// column 0, or a JSON member at most one indent level in.
var topLevel = regexp.MustCompile(`(?m)^(?:["']?(?:openapi|swagger)["']?[ \t]*:|[ \t]{0,4}"(?:openapi|swagger)"[ \t]*:)`)

// Adapter is the openapi adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.OpenAPI.
func (Adapter) ID() contract.ID { return contract.OpenAPI }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Match claims YAML and JSON files whose sniff shows an openapi/swagger key.
func (Adapter) Match(path core.RepoPath, sniff contract.Sniff) (int, bool) {
	if f, ok := config.FormatOf(path); !ok || (f != config.YAML && f != config.JSON) {
		return 0, false
	}
	if topLevel.Match(sniff) {
		return MatchScore, true
	}
	return 0, false
}

// Extract reads one OpenAPI file; anything that is not one is read as config.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	format, ok := config.FormatOf(in.Path)
	if !ok || (format != config.YAML && format != config.JSON) || len(in.Bytes) > text.SourceOnlyThreshold {
		return config.Adapter{}.Extract(ctx, in)
	}
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	n := text.Normalise(in.Bytes)
	root, err := config.Parse(format, n.Text, maxDepth)
	if err != nil {
		if errors.Is(err, config.ErrSyntax) {
			return config.NewOutput(in, n), nil
		}
		return contract.Output{}, err
	}
	if _, isAPI := root.Get("openapi"); !isAPI {
		if _, isAPI = root.Get("swagger"); !isAPI {
			return config.Adapter{}.Extract(ctx, in)
		}
	}
	out := config.NewOutput(in, n)
	if info, ok := root.Get("info"); ok {
		if t, ok := info.Get("title"); ok && strings.TrimSpace(t.Text) != "" {
			out.Content.Title, out.Content.TitleSource = strings.TrimSpace(t.Text), doc.TitleFromAdapter
		}
	}
	add := adder{out: &out, n: n, seen: map[string]bool{}}
	if paths, ok := root.Get("paths"); ok {
		add.operations(paths)
	}
	// OpenAPI 3 keeps schemas in components, Swagger 2 in definitions.
	if comp, ok := root.Get("components"); ok {
		if schemas, ok := comp.Get("schemas"); ok {
			add.schemas(schemas, "#/components/schemas/")
		}
	}
	if defs, ok := root.Get("definitions"); ok {
		add.schemas(defs, "#/definitions/")
	}
	return out, nil
}

type adder struct {
	out  *contract.Output
	n    *text.Normalised
	seen map[string]bool
}

func (a *adder) operations(paths *config.Node) {
	for i := range paths.Entries {
		route := &paths.Entries[i]
		for _, method := range methods {
			op, ok := entry(route.Value, method)
			if !ok {
				continue
			}
			upper := strings.ToUpper(method)
			sig := upper + " " + route.Key
			key, name := sig, sig
			if id, ok := op.Value.Get("operationId"); ok && strings.TrimSpace(id.Text) != "" {
				key = strings.TrimSpace(id.Text)
				name = key
			}
			if a.seen["op:"+key] {
				continue
			}
			a.seen["op:"+key] = true
			rng := a.n.Map.Range(op.Start, op.End)
			a.out.Entities = append(a.out.Entities, contract.EntityRecord{
				Kind: contract.EntityAPIOp, Key: key, Name: name, Value: sig,
				Range: rng, RuleID: RuleOperation, Basis: doc.BasisObserved,
			})
			if a.seen["sym:"+sig] {
				continue
			}
			a.seen["sym:"+sig] = true
			a.out.Symbols = append(a.out.Symbols, a.symbol(name, sig, srccontract.SymbolEndpoint, "paths", sig, op))
		}
	}
}

func (a *adder) schemas(schemas *config.Node, pointer string) {
	for i := range schemas.Entries {
		e := &schemas.Entries[i]
		qn := pointer + e.Key
		if e.Key == "" || a.seen["sym:"+qn] {
			continue
		}
		a.seen["sym:"+qn] = true
		a.out.Symbols = append(a.out.Symbols, a.symbol(e.Key, qn, srccontract.SymbolType, strings.TrimSuffix(pointer, "/"), qn, e))
	}
}

func (a *adder) symbol(name, qualified string, kind srccontract.SymbolKind, container, signature string, e *config.Entry) srccontract.Symbol {
	sum := sha256.Sum256([]byte(signature))
	body := sha256.Sum256(a.n.Text[min(e.Start, len(a.n.Text)):min(e.End, len(a.n.Text))])
	return srccontract.Symbol{
		Name: name, QualifiedName: qualified, Kind: kind, Container: container,
		Range: a.n.Map.Range(e.Start, e.End), Signature: signature,
		SignatureHash: hex.EncodeToString(sum[:]), BodyHash: hex.EncodeToString(body[:]),
	}
}

// entry returns the entry of a mapping named key.
func entry(n *config.Node, key string) (*config.Entry, bool) {
	if n == nil {
		return nil, false
	}
	for i := range n.Entries {
		if n.Entries[i].Key == key {
			return &n.Entries[i], true
		}
	}
	return nil, false
}
