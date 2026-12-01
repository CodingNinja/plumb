package main

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// mcpTarget writes the MCP tool definitions for every op with x-mcp-tool. MCP tools are JSON Schema already, so
// each op maps one to one: inputSchema is the params object without _meta (the bridge fills it), outputSchema is
// the result type, and named types become $defs.
type mcpTarget struct{}

func (mcpTarget) Name() string { return "mcp" }

func (mcpTarget) Generate(m *Model) ([]File, error) {
	var tools []*node
	for _, meth := range m.Methods {
		if meth.MCPTool == "" {
			continue
		}
		in := &schemaBuilder{m: m}
		var props []member
		var required []*node
		for _, f := range meth.Params.Fields {
			if f.JSONName == "_meta" {
				continue
			}
			s := in.rewrite(f.Schema)
			if f.Description != "" && s.get("description") == nil {
				s.members = append(s.members, member{"description", strNode(f.Description)})
			}
			props = append(props, member{f.JSONName, s})
			if f.Required {
				required = append(required, strNode(f.JSONName))
			}
		}
		input := objNode(member{"type", strNode("object")}, member{"properties", objNode(props...)})
		if len(required) > 0 {
			input.members = append(input.members, member{"required", arrNode(required...)})
		}
		in.addDefs(input)
		out := &schemaBuilder{m: m}
		output := out.rewrite(withoutMeta(meth.Result.Schema))
		out.addDefs(output)
		desc := meth.Summary
		if meth.Description != "" {
			desc += " " + meth.Description
		}
		ro := readOnly(meth)
		hints := []member{{"readOnlyHint", boolNode(ro)}}
		if !ro {
			// A write tool only queues something for a person to review, and a repeat with the same
			// idempotency key returns the first result: it never destroys anything (APP_DESIGN 12.2).
			hints = append(hints, member{"destructiveHint", boolNode(false)})
		}
		hints = append(hints, member{"idempotentHint", boolNode(true)}, member{"openWorldHint", boolNode(false)})
		tool := objNode(
			member{"name", strNode(meth.MCPTool)},
			member{"description", strNode(desc)},
			member{"inputSchema", input},
			member{"outputSchema", output},
			member{"annotations", objNode(hints...)},
		)
		tools = append(tools, objNode(member{"method", strNode(meth.Name)}, member{"tool", tool}))
	}
	doc := objNode(
		member{"generated", strNode("by plumb-protogen " + sourceNote(m) + "; do not edit")},
		member{"protocol", strNode(m.Protocol)},
		member{"tools", arrNode(tools...)},
	)
	var b strings.Builder
	doc.writeJSON(&b, "", nil)
	b.WriteString("\n")
	return []File{{Path: goDir + "/mcp_tools.json", Content: []byte(b.String())}}, nil
}

// readOnly is the MCP readOnlyHint (APP_DESIGN 12.2: reads true, writes false): an op is read-only when it is not
// an idempotent-keyed write and its x-permission is not a write permission.
func readOnly(meth *Method) bool {
	return !meth.Idempotent && !slices.Contains(writePerms, meth.Permission)
}

// schemaBuilder copies catalogue schemas into one self-contained schema, collecting referenced types as $defs.
type schemaBuilder struct {
	m    *Model
	defs []string
}

// rewrite copies s, pointing $ref at #/$defs/<Name> and dropping $schema, $id and x- members.
func (sb *schemaBuilder) rewrite(s *node) *node {
	switch s.kind {
	case '{':
		out := &node{kind: '{'}
		for _, mem := range s.members {
			switch {
			case mem.key == "$schema" || mem.key == "$id" || strings.HasPrefix(mem.key, "x-"):
			case mem.key == "$ref" && mem.val.kind == '"':
				name := strings.TrimSuffix(path.Base(mem.val.str), ".json")
				sb.need(name)
				out.members = append(out.members, member{"$ref", strNode("#/$defs/" + name)})
			default:
				out.members = append(out.members, member{mem.key, sb.rewrite(mem.val)})
			}
		}
		return out
	case '[':
		out := &node{kind: '['}
		for _, it := range s.items {
			out.items = append(out.items, sb.rewrite(it))
		}
		return out
	default:
		c := *s
		return &c
	}
}

func (sb *schemaBuilder) need(name string) {
	if !slices.Contains(sb.defs, name) {
		sb.defs = append(sb.defs, name)
	}
}

// addDefs rewrites every needed type (which may need more) and attaches them, sorted, as $defs of root.
func (sb *schemaBuilder) addDefs(root *node) {
	done := map[string]*node{}
	// rewrite may need more types; work through the list until nothing new appears.
	for pending := slices.Clone(sb.defs); len(pending) > 0; {
		name := pending[0]
		pending = pending[1:]
		if done[name] != nil {
			continue
		}
		before := len(sb.defs)
		done[name] = sb.rewrite(sb.m.byName[name].Schema)
		pending = append(pending, sb.defs[before:]...)
	}
	if len(done) == 0 {
		return
	}
	names := slices.Sorted(maps.Keys(done))
	defs := &node{kind: '{'}
	for _, n := range names {
		defs.members = append(defs.members, member{n, done[n]})
	}
	root.members = append(root.members, member{"$defs", defs})
}

// withoutMeta copies a result schema without its top-level _meta property (and its required entry). ResultMeta is
// protocol-level freshness, not tool output: the MCP bridge moves it into CallToolResult._meta, so structuredContent
// never carries it and must still conform to outputSchema (MCP: servers MUST conform).
func withoutMeta(s *node) *node {
	if s.kind != '{' {
		return s
	}
	out := &node{kind: '{'}
	for _, mem := range s.members {
		switch {
		case mem.key == "properties" && mem.val.kind == '{':
			props := &node{kind: '{'}
			for _, p := range mem.val.members {
				if p.key != "_meta" {
					props.members = append(props.members, p)
				}
			}
			out.members = append(out.members, member{"properties", props})
		case mem.key == "required" && mem.val.kind == '[':
			req := &node{kind: '['}
			for _, it := range mem.val.items {
				if it.kind != '"' || it.str != "_meta" {
					req.items = append(req.items, it)
				}
			}
			out.members = append(out.members, member{"required", req})
		default:
			out.members = append(out.members, mem)
		}
	}
	return out
}
