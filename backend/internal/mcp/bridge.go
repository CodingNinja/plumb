// Package mcp is the stdio MCP bridge behind `plumb mcp` (APP_DESIGN 12.2, AM1 3). It is a plumb.v1 client of
// plumbd's local door, as the agent principal: it lists the profile's tools from the generated catalogue without
// connecting (so a session started before plumbd still has them), connects on the first call and again after a
// drop, forwards each tools/call to its op, and returns the op's result as structuredContent plus a short
// sanitised text. It reads no git, no SQLite, writes no files, uses no network.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"plumb.app/backend/internal/protocol/gen"
)

// Profile selects which tools the bridge offers (`--tools`).
type Profile string

// The tool profiles of APP_DESIGN 12.5.
const (
	ProfileCore Profile = "core"
	ProfileAll  Profile = "all"
	// ProfileRead offers the core tools that only read; the four that queue a write are left out.
	ProfileRead Profile = "read"
)

// coreTools is the §12.1 core profile as data: the 13 tools of §12.2.1 and §12.2.2, plus list_decision_docs (the
// document listing m8a-01 added next to find_decisions). A tool that is not in the generated catalogue, or whose op
// plumbd does not serve, is simply not listed.
var coreTools = []string{
	"get_context", "search", "get_document", "get_authoritative", "docs_for_paths", "impact_of_changes",
	"find_decisions", "check_prior_decisions", "before_create_doc",
	"propose_change", "register_decision", "supersede", "report_session",
	"list_decision_docs",
}

// extendedTools are the v1 extras of `--tools all` (APP_DESIGN 12.2.3): the profile is core plus these three, so
// the catalogue's plumbing ops (system_ping, account_get) are never offered as tools.
var extendedTools = []string{"get_agent_instructions", "check_freshness", "get_history"}

// codeMethodNotFound is JSON-RPC's "method not found": an older plumbd than the bridge's catalogue.
const codeMethodNotFound = -32601

// Repo resolutions the bridge reports in index.resolution (APP_DESIGN 12.2).
const (
	resolutionRoots    = "roots"
	resolutionArg      = "arg"
	resolutionCwd      = "cwd"
	resolutionRepoPath = "repo_path"
)

// Config configures a Bridge.
type Config struct {
	// Socket is plumbd's Unix socket path; ValidateSocket must accept it. Empty means DefaultSocket.
	Socket string
	// Repo is the --repo value: "" or "auto" means the working directory, anything else a path.
	Repo    string
	Profile Profile
	// Version is the bridge's version, reported in MCP serverInfo.
	Version string
	// Getwd returns the working directory; nil means os.Getwd.
	Getwd func() (string, error)
	// TraceID returns a fresh trace id; nil means a random one.
	TraceID func() string
}

// tool is one generated MCP tool and the op behind it.
type tool struct {
	Method string   `json:"method"`
	Tool   sdk.Tool `json:"tool"`
	repo   bool     // the input schema has repo_path
	render renderFn // text rendering, nil for ops without one
}

// Bridge is the MCP server.
type Bridge struct {
	cfg   Config
	door  *door
	tools []*tool // the profile's tools, from the catalogue
	roots rootsCache
}

// New builds a Bridge; the catalogue is the generated mcp_tools.json.
func New(cfg *Config) (*Bridge, error) {
	c := *cfg
	if c.Socket == "" {
		c.Socket = DefaultSocket()
	}
	if err := ValidateSocket(c.Socket); err != nil {
		return nil, err
	}
	if c.Profile == "" {
		c.Profile = ProfileCore
	}
	if c.Profile != ProfileCore && c.Profile != ProfileAll && c.Profile != ProfileRead {
		return nil, fmt.Errorf("unknown tool profile %q: use core, read or all", c.Profile)
	}
	if c.Getwd == nil {
		c.Getwd = os.Getwd
	}
	if c.TraceID == nil {
		c.TraceID = newTraceID
	}
	var catalogue struct {
		Tools []*tool `json:"tools"`
	}
	if err := json.Unmarshal(gen.MCPTools(), &catalogue); err != nil {
		return nil, fmt.Errorf("generated MCP catalogue is unreadable: %w", err)
	}
	b := &Bridge{cfg: c, door: newDoor(c.Socket)}
	for _, t := range catalogue.Tools {
		inCore := slices.Contains(coreTools, t.Tool.Name)
		if (c.Profile == ProfileCore || c.Profile == ProfileRead) && !inCore {
			continue
		}
		if c.Profile == ProfileAll && !inCore && !slices.Contains(extendedTools, t.Tool.Name) {
			continue
		}
		if c.Profile == ProfileRead && t.write() {
			continue
		}
		t.repo = hasRepoPath(t.Tool.InputSchema)
		t.render = renderers[t.Method]
		b.tools = append(b.tools, t)
	}
	return b, nil
}

// write is true for a tool that queues a write (readOnlyHint false): propose_change, register_decision, supersede
// and report_session.
func (t *tool) write() bool { return t.Tool.Annotations != nil && !t.Tool.Annotations.ReadOnlyHint }

func hasRepoPath(schema any) bool {
	m, _ := schema.(map[string]any)
	props, _ := m["properties"].(map[string]any)
	_, ok := props["repo_path"]
	return ok
}

// Server returns the MCP server with the profile's whole generated tool list. It does not connect: the list is
// static, so a session that started before plumbd (or while it restarts) has every tool, and each call connects
// when it needs to. A call whose op this plumbd does not serve answers that in plain words.
func (b *Bridge) Server(_ context.Context) *sdk.Server {
	srv := sdk.NewServer(&sdk.Implementation{Name: gen.MCPBridgeClientName, Version: b.cfg.Version}, &sdk.ServerOptions{
		RootsListChangedHandler: func(context.Context, *sdk.RootsListChangedRequest) { b.roots.invalidate() },
	})
	for _, t := range b.tools {
		tl := t.Tool
		srv.AddTool(&tl, b.handler(t))
	}
	b.addResources(srv)
	return srv
}

// Run serves MCP on in/out until the client closes them or ctx ends.
func (b *Bridge) Run(ctx context.Context, in io.ReadCloser, out io.WriteCloser) error {
	defer b.door.close()
	return b.Server(ctx).Run(ctx, &sdk.IOTransport{Reader: in, Writer: out})
}

func (b *Bridge) handler(t *tool) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		if req.Session != nil {
			ctx = context.WithValue(ctx, sessionKey{}, req.Session)
			if ip := req.Session.InitializeParams(); ip != nil && ip.ClientInfo != nil {
				ctx = context.WithValue(ctx, clientKey{}, *ip.ClientInfo)
			}
		}
		return b.call(ctx, t, req.Params.Arguments), nil
	}
}

// clientKey carries the MCP client's initialize.clientInfo (name, version) to call, which forwards it to plumbd so
// the daemon can tell which agent is on the other end (as-04).
type clientKey struct{}

// mcpMeta is the `mcp` member of a call's _meta: the client that called, and the tool it called.
func mcpMeta(ctx context.Context, tool string) string {
	m := map[string]string{"tool": tool}
	if ci, ok := ctx.Value(clientKey{}).(sdk.Implementation); ok {
		m["client"], m["client_version"] = ci.Name, ci.Version
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func (b *Bridge) call(ctx context.Context, t *tool, args jsontext.Value) *sdk.CallToolResult {
	params := map[string]jsontext.Value{}
	if len(args) > 0 && string(args) != "null" {
		if err := json.Unmarshal(args, &params); err != nil {
			return failure("invalid_params", "the tool arguments must be a JSON object")
		}
	}
	resolution := resolutionRepoPath
	caller := ""
	if t.repo {
		var given string
		if v, ok := params["repo_path"]; ok {
			_ = json.Unmarshal(v, &given)
		}
		caller = given
		if given == "" {
			path, res, err := b.defaultRepo(ctx)
			if err != nil {
				return failure("invalid_params", err.Error())
			}
			resolution = res
			caller = path
			params["repo_path"] = jsontext.Value(mustQuote(path))
		}
	}
	trace := b.cfg.TraceID()
	if t.write() {
		// A write op needs an idempotency key (WriteMeta). Each tool call is its own write: the tool's own
		// idempotency_key argument, when given, is what dedupes a repeated submission (APP_DESIGN 12.2.2).
		params["_meta"] = jsontext.Value(`{"trace_id":` + mustQuote(trace) + `,"idempotency_key":` + mustQuote("mcp-"+trace) + `,"mcp":` + mcpMeta(ctx, t.Tool.Name) + `}`)
	} else {
		params["_meta"] = jsontext.Value(`{"trace_id":` + mustQuote(trace) + `,"mcp":` + mcpMeta(ctx, t.Tool.Name) + `}`)
	}
	raw, err := b.door.call(ctx, t.Method, params)
	if err != nil {
		if rpc := new(gen.RPCError); errors.As(err, &rpc) {
			if rpc.Code == codeMethodNotFound {
				return failure("unavailable", fmt.Sprintf("Plumb's background helper is older than this tool and can't do %s yet. Open Plumb; if it is already open, quit it and open it again. If that doesn't help, update Plumb.", t.Tool.Name))
			}
			code := "internal"
			if rpc.Data != nil {
				code = string(rpc.Data.PlumbCode)
			}
			return failure(code, rpc.Message)
		}
		if errors.Is(err, errUnreachable) {
			return failure("unavailable", fmt.Sprintf("Plumb isn't running, so this can't be answered right now. Open the Plumb app; if it is already open, quit it and open it again. (Could not reach plumbd at %s.)", b.cfg.Socket))
		}
		return failure("internal", err.Error())
	}
	return b.result(t, raw, resolution, caller)
}

// defaultRepo is the repo_path for a call that gave none, in APP_DESIGN 12.2's order: the client's MCP roots
// (resolution roots), else --repo <path> (arg), else the working directory (cwd). Re-evaluated on every call, so a
// moved working directory or a changed workspace is followed.
func (b *Bridge) defaultRepo(ctx context.Context) (path, resolution string, err error) {
	if p, ok, err := b.rootRepo(ctx); err != nil {
		return "", "", err
	} else if ok {
		return p, resolutionRoots, nil
	}
	if r := b.cfg.Repo; r != "" && r != "auto" {
		abs, err := filepath.Abs(r)
		if err != nil {
			return "", "", fmt.Errorf("--repo %q: %w", r, err)
		}
		return abs, resolutionArg, nil
	}
	wd, err := b.cfg.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("the working directory is unknown (%w): pass repo_path or --repo <path>", err)
	}
	return wd, resolutionCwd, nil
}

// result turns an op result into an MCP result: structuredContent without _meta, which moves to the result's
// _meta, index.resolution set to the bridge's value, and a short text rendering behind the trust notice. Secrets
// are masked first (maskResult), so neither part carries one.
func (b *Bridge) result(t *tool, raw jsontext.Value, resolution, caller string) *sdk.CallToolResult {
	raw = maskResult(raw) // the one secret boundary: structuredContent and the text both come from raw
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(raw, &obj); err != nil {
		return failure("internal", "plumbd sent a result the bridge cannot read")
	}
	res := &sdk.CallToolResult{}
	if m, ok := obj["_meta"]; ok {
		var meta map[string]any
		if json.Unmarshal(m, &meta) == nil {
			res.Meta = sdk.Meta(meta)
		}
		delete(obj, "_meta")
	}
	otherCopy := ""
	if t.repo {
		if idx, ok := obj["index"]; ok {
			var index map[string]jsontext.Value
			if json.Unmarshal(idx, &index) == nil {
				otherCopy = otherCopyNotice(caller, index)
				index["resolution"] = jsontext.Value(mustQuote(resolution))
				if v, err := json.Marshal(index); err == nil {
					obj["index"] = v
				}
			}
		}
	}
	structured, err := json.Marshal(obj)
	if err != nil {
		return failure("internal", "the result cannot be encoded")
	}
	res.StructuredContent = rawJSON(structured)
	text := gen.TrustNotice
	if otherCopy != "" {
		text += "\n" + otherCopy
	}
	if t.render != nil {
		if body := t.render(raw); body != "" {
			text += "\n" + body
		}
	}
	res.Content = []sdk.Content{&sdk.TextContent{Text: text}}
	return res
}

// failure is a tool result with isError: the plumb code and message, never a protocol error.
func failure(code, message string) *sdk.CallToolResult {
	return &sdk.CallToolResult{
		IsError: true,
		Content: []sdk.Content{&sdk.TextContent{Text: sanitise(code+": "+message, maxLine)}},
	}
}

// rawJSON is already-encoded JSON that any encoder passes through.
type rawJSON []byte

// MarshalJSON implements json.Marshaler.
func (r rawJSON) MarshalJSON() ([]byte, error) { return r, nil }

func mustQuote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

func newTraceID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "plumb-mcp"
	}
	return "mcp-" + hex.EncodeToString(b[:])
}
