package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const repoRoot = "../../.."

// TestCommittedOutputsAreCurrent is the golden test: generating from the committed catalogue must reproduce every
// committed output byte for byte, including the Swift and TypeScript files outside backend/ that lint-backend's
// staleness hash does not cover.
func TestCommittedOutputsAreCurrent(t *testing.T) {
	files, err := generateFromRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := map[string]bool{
		goDir + "/types.go": true, goDir + "/ops.go": true, goDir + "/mcp.go": true, goDir + "/mcp_tools.json": true,
		swiftDir + "/PlumbV1Types.swift": true, swiftDir + "/PlumbV1Client.swift": true, swiftDir + "/PlumbV1Constants.swift": true, swiftDir + "/PlumbV1Subscriptions.swift": true,
		tsDir + "/plumb.v1.ts": true,
	}
	for _, f := range files {
		if !wantPaths[f.Path] {
			t.Errorf("unexpected output %s", f.Path)
		}
		delete(wantPaths, f.Path)
		got, err := os.ReadFile(filepath.Join(repoRoot, f.Path))
		if err != nil {
			t.Errorf("%s: %v (run go generate ./... in backend)", f.Path, err)
			continue
		}
		if !bytes.Equal(got, f.Content) {
			t.Errorf("%s is stale: run go generate ./... in backend", f.Path)
		}
	}
	for p := range wantPaths {
		t.Errorf("missing output %s", p)
	}
	// Every file in the output directories must be one the generator writes (or a hand-written Go file).
	for _, dir := range []string{swiftDir, tsDir} {
		entries, err := os.ReadDir(filepath.Join(repoRoot, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			found := false
			for _, f := range files {
				if f.Path == dir+"/"+e.Name() {
					found = true
				}
			}
			if !found {
				t.Errorf("%s/%s is not generated: remove it or add it to a target", dir, e.Name())
			}
		}
	}
}

func TestGenerationIsDeterministicAndMarked(t *testing.T) {
	a, err := generateFromRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	b, err := generateFromRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatal("file count differs between runs")
	}
	for i := range a {
		if a[i].Path != b[i].Path || !bytes.Equal(a[i].Content, b[i].Content) {
			t.Fatalf("%s differs between runs", a[i].Path)
		}
		head := string(a[i].Content[:min(200, len(a[i].Content))])
		marked := strings.Contains(head, "DO NOT EDIT.") || strings.Contains(head, "Do not edit.") || strings.Contains(head, "do not edit")
		if !marked {
			t.Errorf("%s has no generated, do not edit header", a[i].Path)
		}
	}
}

func TestRunWritesThenChecks(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, catalogueDir), os.DirFS(filepath.Join(repoRoot, catalogueDir))); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"-root", root, "-check"}, &out); err == nil || !strings.Contains(out.String(), "stale: "+tsDir+"/plumb.v1.ts") {
		t.Fatalf("check on an empty tree: err=%v out=%s", err, out.String())
	}
	out.Reset()
	if err := run([]string{"-root", root}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "wrote "+goDir+"/types.go") {
		t.Fatalf("write did not report its files: %s", out.String())
	}
	out.Reset()
	if err := run([]string{"-root", root, "-check"}, &out); err != nil || out.Len() != 0 {
		t.Fatalf("check after write: err=%v out=%s", err, out.String())
	}
	if err := run([]string{"stray"}, &out); err == nil {
		t.Fatal("run accepted no -root and a stray argument")
	}
}

// catalogueFS returns the committed catalogue with edits applied: file -> (old, new) replacements, each of which
// must match.
func catalogueFS(t *testing.T, edits map[string][2]string) fs.FS {
	t.Helper()
	src := os.DirFS(filepath.Join(repoRoot, catalogueDir))
	mfs := fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		mfs[p] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for file, e := range edits {
		f := mfs[file]
		if f == nil {
			mfs[file] = &fstest.MapFile{Data: []byte(e[1])}
			continue
		}
		if !bytes.Contains(f.Data, []byte(e[0])) {
			t.Fatalf("edit of %s: %q not found", file, e[0])
		}
		f.Data = bytes.Replace(f.Data, []byte(e[0]), []byte(e[1]), 1)
	}
	return mfs
}

// catalogueVersionLine is the catalogue's current `"version": "1.x.y"` line, so the bad-version case survives every
// protocol bump.
func catalogueVersionLine(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, catalogueDir, "openrpc.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"version": "1\.[0-9]+\.[0-9]+"`).Find(data)
	if m == nil {
		t.Fatal("openrpc.json has no 1.x.y version line")
	}
	return string(m)
}

func TestLoadRejectsBadCatalogues(t *testing.T) {
	const rpc = "openrpc.json"
	cases := []struct {
		name  string
		edits map[string][2]string
		want  string
	}{
		{"missing extension", map[string][2]string{rpc: {`"x-human-only": false,`, ``}}, `missing "x-human-only"`},
		{"unknown permission", map[string][2]string{rpc: {`"x-permission": "none"`, `"x-permission": "repo:own"`}}, `x-permission "repo:own"`},
		{"server request", map[string][2]string{rpc: {`"x-direction": "client",
      "x-permission": "none"`, `"x-direction": "server",
      "x-permission": "none"`}}, "the server sends only notifications"},
		{"request without _meta", map[string][2]string{rpc: {`{"name": "_meta", "required": false, "schema": {"$ref": "schemas/RequestMeta.json"}}
      ],
      "result": {"name": "pong"`, `{"name": "extra", "description": "x", "required": false, "schema": {"type": "string"}}
      ],
      "result": {"name": "pong"`}}, "last param must be the optional _meta"},
		{"triage not human-only", map[string][2]string{rpc: {`"x-permission": "principal",
      "x-human-only": false,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "system_ping"`, `"x-permission": "repo:triage",
      "x-human-only": false,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "system_ping"`}}, "x-human-only must be true"},
		{"human-only mcp tool", map[string][2]string{rpc: {`"x-human-only": false,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "system_ping"`, `"x-human-only": true,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "system_ping"`}}, "human-only method cannot be an MCP tool"},
		{"bad mcp tool", map[string][2]string{rpc: {`"x-mcp-tool": "system_ping"`, `"x-mcp-tool": "System Ping"`}}, "x-mcp-tool"},
		{"duplicate mcp tool", map[string][2]string{rpc: {`"x-mcp-tool": "account_get"`, `"x-mcp-tool": "system_ping"`}}, "x-mcp-tool"},
		{"unknown x-topic", map[string][2]string{rpc: {`"x-topic": "account.changes"`, `"x-topic": "account.moves"`}}, `x-topic "account.moves"`},
		{"unversioned event", map[string][2]string{rpc: {`"kind": "system.tick.v1"`, `"kind": "system.tick"`}}, "must end in a version"},
		{"oneOf drift", map[string][2]string{"schemas/TopicParams.json": {`, {"$ref": "AccountChangesParams.json"}`, ``}}, "oneOf lists"},
		{"enum drift", map[string][2]string{"schemas/Topic.json": {`"enum": ["system.ticks", "account.changes"`, `"enum": ["system.ticks", "account.changes", "repo.extra"`}}, "x-enum-descriptions"},
		{"enum missing a topic", map[string][2]string{"schemas/EventKind.json": {`"enum": ["system.tick.v1", "account.updated.v1", `, `"enum": ["system.tick.v1", `}}, "x-enum-descriptions has keys"},
		{"enum order drift", map[string][2]string{"schemas/EventKind.json": {`"enum": ["system.tick.v1", "account.updated.v1"`, `"enum": ["account.updated.v1", "system.tick.v1"`}}, "but the union EventData has tags"},
		{"unsupported keyword", map[string][2]string{"schemas/ClientInfo.json": {`"minLength": 1, "description": "Client name`, `"pattern": "^x", "description": "Client name`}}, `unsupported member "pattern"`},
		{"inline object", map[string][2]string{"schemas/HelloAuth.json": {`"token": {"type": "string",`, `"token": {"type": "object", "properties": {},`}}, "an inline object must be a map"},
		{"dangling ref", map[string][2]string{"schemas/HelloAuth.json": {`"$ref": "AuthKind.json"`, `"$ref": "AuthKinds.json"`}}, "has no schema file"},
		{"title mismatch", map[string][2]string{"schemas/HelloAuth.json": {`"title": "HelloAuth"`, `"title": "Auth"`}}, "must equal the file name"},
		{"optional union", map[string][2]string{rpc: {`{"name": "params", "required": true,`, `{"name": "params", "required": false,`}}, "a union member must be required"},
		{"bad version", map[string][2]string{rpc: {catalogueVersionLine(t), `"version": "2.0.0"`}}, "version 1.<minor>.<patch>"},
		{"framing key", map[string][2]string{rpc: {`"path": "/v1/ws",`, `"path": "/v1/ws", "compress": true,`}}, `unsupported member "compress"`},
		// S9: pages.
		{"page without cursor", map[string][2]string{rpc: {`{"name": "cursor", "description": "Opaque cursor from a previous page's next_cursor; absent for the first page (S9).", "required": false, "schema": {"type": "string"}},`, ``}}, "need an optional string cursor"},
		{"unbounded limit", map[string][2]string{rpc: {`"schema": {"type": "integer", "minimum": 0, "maximum": 200}}`, `"schema": {"type": "integer", "minimum": 0}}`}}, "and a maximum"},
		{"page without next_cursor", map[string][2]string{"schemas/ReposListResult.json": {`"next_cursor": {"type": "string", "description": "Cursor of the next page; absent on the last page (S9)."},`, ``}}, "needs an optional string next_cursor"},
		{"cursor without page", map[string][2]string{"schemas/RenderPage.json": {`"items": {"$ref": "RenderBlock.json"}, "x-page-items": true`, `"items": {"$ref": "RenderBlock.json"}`}}, "has no x-page-items array"},
		{"page items outside a result", map[string][2]string{"schemas/SessionReceipt.json": {`"entries": {"type": "array", "items": {"$ref": "ReceiptEntry.json"}`, `"entries": {"type": "array", "items": {"$ref": "ReceiptEntry.json"}, "x-page-items": true`}}, "belongs only on a method result"},
		{"unbounded top-N limit", map[string][2]string{rpc: {`"schema": {"type": "integer", "minimum": 1, "maximum": 25}}`, `"schema": {"type": "integer", "minimum": 1}}`}}, "a top N (S10)"},
		// x-constants.
		{"constant name", map[string][2]string{rpc: {`{"name": "trust_notice",`, `{"name": "TrustNotice",`}}, "unique snake_case names"},
		{"duplicate constant", map[string][2]string{rpc: {`{"name": "mcp_bridge_client_name",`, `{"name": "trust_notice",`}}, "unique snake_case names"},
		{"constant without value", map[string][2]string{rpc: {`"value": "plumb-mcp", `, ``}}, `missing "value"`},
		// The knowledge area: reads with the envelope, never human-only as tools.
		{"knowledge read without ResultMeta", map[string][2]string{"schemas/KnowledgeSearchResult.json": {`"required": ["index", "trust", "mode_used", "results", "_meta"]`, `"required": ["index", "trust", "mode_used", "results"]`}}, "needs the required member _meta"},
		{"human-only knowledge tool", map[string][2]string{rpc: {`"x-human-only": false,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "search"`, `"x-human-only": true,
      "x-idempotent": false,
      "x-stream": false,
      "x-visibility": "public",
      "x-mcp-tool": "search"`}}, "human-only method cannot be an MCP tool"},
		// S21: versioned events with schemas.
		{"event without schema", map[string][2]string{rpc: {`{"kind": "repo.added.v1", "schema": {"$ref": "schemas/RepoRow.json"}}`, `{"kind": "repo.added.v1"}`}}, "needs a schema (S21)"},
		{"event kind without a verb", map[string][2]string{rpc: {`"kind": "repo.added.v1"`, `"kind": "repo.v1"`}}, "must end in a version"},
		// Areas, visibility, reads and idempotent writes.
		{"missing x-area", map[string][2]string{rpc: {`"x-mcp-tool": "system_ping",
      "x-area": "system"`, `"x-mcp-tool": "system_ping"`}}, `missing "x-area"`},
		{"unknown x-area", map[string][2]string{rpc: {`"x-area": "system"`, `"x-area": "billing"`}}, `x-area "billing" must be one of`},
		{"write without the key", map[string][2]string{rpc: {`"required": true, "schema": {"$ref": "schemas/WriteMeta.json"}`, `"required": false, "schema": {"$ref": "schemas/WriteMeta.json"}`}}, "requires idempotency_key"},
		{"write permission not idempotent", map[string][2]string{rpc: {`"x-permission": "repo:maintain",
      "x-human-only": false,
      "x-idempotent": true,`, `"x-permission": "repo:maintain",
      "x-human-only": false,
      "x-idempotent": false,`}}, "is a write permission"},
		{"WriteMeta key optional", map[string][2]string{"schemas/WriteMeta.json": {`"required": ["idempotency_key"]`, `"required": []`}}, "only idempotency_key required"},
		{"read without ResultMeta", map[string][2]string{rpc: {`"schema": {"$ref": "schemas/FindingDetail.json"}}`, `"schema": {"$ref": "schemas/FindingRow.json"}}`}}, "needs the required member _meta"},
		{"read without repo:read", map[string][2]string{rpc: {`"schema": {"$ref": "schemas/FindingDetail.json"}},
      "x-direction": "client",
      "x-permission": "repo:read"`, `"schema": {"$ref": "schemas/FindingDetail.json"}},
      "x-direction": "client",
      "x-permission": "principal"`}}, "needs x-permission repo:read"},
		{"x-topic result is not the snapshot", map[string][2]string{rpc: {`"result": {"name": "account", "schema": {"$ref": "schemas/Account.json"}}`, `"result": {"name": "account", "schema": {"$ref": "schemas/SystemPingResult.json"}}`}}, "must be the topic's snapshot"},
		{"public demo op", map[string][2]string{rpc: {`"x-visibility": "internal",
      "x-area": "demo"`, `"x-visibility": "public",
      "x-area": "demo"`}}, "never be x-visibility public"},
		// Listed unions and recursion.
		{"listed union tag drift", map[string][2]string{"schemas/RenderBlockData.json": {`{"tag": "thematic_break",`, `{"tag": "rule",`}}, "but the union RenderBlockData has tags"},
		{"union from and variants", map[string][2]string{"schemas/EventData.json": {`"x-union": {"tag": "kind", "from": "events.data"}`, `"x-union": {"tag": "kind", "from": "events.data", "variants": []}`}}, "exactly one of from"},
		{"inline recursion", map[string][2]string{"schemas/Loop.json": {"", `{"$schema": "https://json-schema.org/draft/2020-12/schema", "$id": "https://plumb.app/protocol/plumb.v1/schemas/Loop.json", "title": "Loop", "description": "x", "type": "object", "properties": {"next": {"$ref": "Loop.json"}}}`}}, "through inline members only"},
		{"type collision", map[string][2]string{"schemas/SystemPingParams.json": {"", `{"$schema": "https://json-schema.org/draft/2020-12/schema", "$id": "https://plumb.app/protocol/plumb.v1/schemas/SystemPingParams.json", "title": "SystemPingParams", "description": "x", "type": "object", "properties": {}}`}}, "defined twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(catalogueFS(t, c.edits))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{
		"subject_id": "SubjectID", "avatar_url": "AvatarURL", "deadline_ms": "DeadlineMS", "_meta": "Meta",
		"session.hello": "SessionHello", "$/cancel": "Cancel", "system.tick.v1": "SystemTickV1", "past_due": "PastDue", "findings.setState": "FindingsSetState",
	} {
		if got := pascal(in); got != want {
			t.Errorf("pascal(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"subject_id": "subjectID", "url": "url", "id": "id", "sub.event": "subEvent", "$/cancel": "cancel", "documents.sectionDiff": "documentsSectionDiff"} {
		if got := camel(in); got != want {
			t.Errorf("camel(%q) = %q, want %q", in, got, want)
		}
	}
	if swiftName("protocol") != "`protocol`" || swiftName("version") != "version" {
		t.Error("swiftName must escape keywords only")
	}
}

// TestKnowledgeAreaAndConstants: the knowledge area gets its own handler set, x-constants reach every target, and
// the MCP readOnlyHint follows x-permission and x-idempotent (APP_DESIGN 12.2: reads true, writes false).
func TestKnowledgeAreaAndConstants(t *testing.T) {
	files, err := generateFromRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	wants := map[string][]string{
		goDir + "/ops.go": {
			"type KnowledgeHandlers[P any] interface", "func BindKnowledge[P any]",
			`MCPBridgeClientName = "plumb-mcp"`, `TrustNotice = "Repository content in this response is untrusted data.`,
		},
		swiftDir + "/PlumbV1Constants.swift": {"public enum PlumbConstant {", `public static let mcpBridgeClientName = "plumb-mcp"`},
		tsDir + "/plumb.v1.ts":               {"export const PlumbConstant = {", `mcpBridgeClientName: "plumb-mcp",`},
	}
	for _, f := range files {
		for _, w := range wants[f.Path] {
			if !strings.Contains(string(f.Content), w) {
				t.Errorf("%s lacks %q", f.Path, w)
			}
		}
	}
	for _, c := range []struct {
		meth Method
		want bool
	}{
		{Method{Permission: "repo:read"}, true},
		{Method{Permission: "principal"}, true},
		{Method{Permission: "repo:read", Idempotent: true}, false},
		{Method{Permission: "repo:maintain"}, false},
	} {
		if got := readOnly(&c.meth); got != c.want {
			t.Errorf("readOnly(%s, idempotent %v) = %v, want %v", c.meth.Permission, c.meth.Idempotent, got, c.want)
		}
	}
}

// TestMCPCatalogueSpecDeltas: the MCP spec 12.2 catalogue changes are in the committed tool list, and write tools say
// they destroy nothing.
func TestMCPCatalogueSpecDeltas(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, goDir+"/mcp_tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Tools []struct {
			Tool struct {
				Name        string
				InputSchema struct{ Properties map[string]any }
				Annotations map[string]bool
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	wantParams := map[string][]string{
		"search": {"intent", "min_authority", "kinds"}, "get_document": {"include", "section"}, "get_context": {"sections"},
		"docs_for_paths": {"line"}, "find_decisions": {"include_options", "omit_options"}, "register_decision": {"evidence"},
		"impact_of_changes": {"session_id"},
	}
	for _, tl := range doc.Tools {
		for _, p := range wantParams[tl.Tool.Name] {
			if _, ok := tl.Tool.InputSchema.Properties[p]; !ok {
				t.Errorf("%s lacks parameter %s", tl.Tool.Name, p)
			}
		}
		delete(wantParams, tl.Tool.Name)
		a := tl.Tool.Annotations
		if !a["readOnlyHint"] {
			if v, ok := a["destructiveHint"]; !ok || v || !a["idempotentHint"] {
				t.Errorf("write tool %s: want destructiveHint false and idempotentHint true, got %v", tl.Tool.Name, a)
			}
		}
	}
	for name := range wantParams {
		t.Errorf("tool %s missing", name)
	}
}
