package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The generator accepts a strict subset of OpenRPC 1.3 and JSON Schema 2020-12 and refuses everything else, so a
// catalogue edit that a target could not express fails loudly instead of generating something half right.

var (
	methodNameRe = regexp.MustCompile(`^(\$/[a-z][a-zA-Z]*|[a-z][a-zA-Z]*(\.[a-z][a-zA-Z]*)*)$`)
	wireNameRe   = regexp.MustCompile(`^_?[a-z][a-z0-9_]*$`)
	typeNameRe   = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	mcpToolRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	tagValueRe   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`)
	minorRe      = regexp.MustCompile(`^1\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	eventKindRe  = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+\.v[1-9][0-9]*$`)
)

var (
	directions   = []string{"client", "server"}
	visibilities = []string{"internal", "app", "public"}
	framingKeys  = []string{
		"subprotocol", "path", "max_text_frame_bytes", "stream_header_bytes", "max_stream_chunk_bytes",
		"handshake_timeout_ms", "heartbeat_interval_ms", "request_id",
	}
)

const (
	requestMetaType = "RequestMeta"
	// writeMetaType is the _meta of an idempotent write: RequestMeta with idempotency_key required (AM1 5.4, S20).
	writeMetaType = "WriteMeta"
)

var (
	// areas are the handler groups of x-area. The first three are served by Handlers and Bind; every other area
	// gets its own <Area>Handlers interface and Bind<Area>.
	areas      = []string{"session", "system", "account", "shell", "reader", "demo", "knowledge"}
	coreAreas  = []string{"session", "system", "account"}
	writePerms = []string{"repo:triage", "repo:maintain", "repo:admin", "org:admin"}
)

// Load reads openrpc.json and schemas/*.json from catalogue and returns the checked model.
func Load(catalogue fs.FS) (*Model, error) {
	l := &loader{fsys: catalogue, m: &Model{byName: map[string]*Type{}}}
	if err := l.loadSchemas(); err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(catalogue, "openrpc.json")
	if err != nil {
		return nil, err
	}
	root, err := parseNode(data)
	if err != nil {
		return nil, fmt.Errorf("openrpc.json: %w", err)
	}
	if err := l.loadRoot(root); err != nil {
		return nil, err
	}
	if err := l.resolveUnions(); err != nil {
		return nil, err
	}
	if err := l.check(); err != nil {
		return nil, err
	}
	slices.SortFunc(l.m.Types, func(a, b *Type) int { return strings.Compare(a.Name, b.Name) })
	return l.m, nil
}

type loader struct {
	fsys fs.FS
	m    *Model
}

func (l *loader) add(t *Type) error {
	if !typeNameRe.MatchString(t.Name) {
		return fmt.Errorf("type name %q must be PascalCase", t.Name)
	}
	if _, dup := l.m.byName[t.Name]; dup {
		return fmt.Errorf("type %s is defined twice", t.Name)
	}
	l.m.byName[t.Name] = t
	l.m.Types = append(l.m.Types, t)
	return nil
}

// loadSchemas creates one named type per schema file, then fills them, so files can refer to each other freely.
func (l *loader) loadSchemas() error {
	names, err := fs.Glob(l.fsys, "schemas/*.json")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errors.New("no schemas/*.json in the catalogue")
	}
	type pending struct {
		t *Type
		n *node
	}
	var all []pending
	for _, file := range names {
		data, err := fs.ReadFile(l.fsys, file)
		if err != nil {
			return err
		}
		n, err := parseNode(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		name := strings.TrimSuffix(path.Base(file), ".json")
		if title, _ := n.stringAt(file, "title", false); title != name {
			return fmt.Errorf("%s: title %q must equal the file name %q", file, title, name)
		}
		if id, _ := n.stringAt(file, "$id", false); !strings.HasSuffix(id, "/"+file) {
			return fmt.Errorf("%s: $id %q must end in /%s", file, id, file)
		}
		t := &Type{Name: name, Schema: n, File: file}
		if err := l.add(t); err != nil {
			return err
		}
		all = append(all, pending{t, n})
	}
	for _, p := range all {
		if err := l.fillNamed(p.t, p.n); err != nil {
			return fmt.Errorf("%s: %w", p.t.File, err)
		}
	}
	return nil
}

func (l *loader) fillNamed(t *Type, n *node) error {
	var err error
	if t.Description, err = n.stringAt(t.Name, "description", true); err != nil {
		return err
	}
	switch {
	case n.has("x-union"):
		if err := n.onlyKeys(t.Name, "$schema", "$id", "title", "description", "x-union", "oneOf"); err != nil {
			return err
		}
		u := n.get("x-union")
		if err := u.onlyKeys(t.Name+" x-union", "tag", "from", "variants"); err != nil {
			return err
		}
		t.Kind = KindUnion
		t.Union = &Union{}
		if t.Union.Tag, err = u.stringAt(t.Name+" x-union", "tag", true); err != nil {
			return err
		}
		if t.Union.From, err = u.stringAt(t.Name+" x-union", "from", false); err != nil {
			return err
		}
		if (t.Union.From == "") == (u.get("variants") == nil) {
			return errors.New("x-union needs exactly one of from (derived from x-topics) and variants (listed)")
		}
		return nil
	case n.get("type") != nil && n.get("type").str == "string":
		if err := n.onlyKeys(t.Name, "$schema", "$id", "title", "description", "type", "enum", "x-open-enum", "x-enum-descriptions"); err != nil {
			return err
		}
		t.Kind = KindEnum
		if v := n.get("x-open-enum"); v != nil {
			t.Open = v.kind == 't'
		}
		enum, descs := n.get("enum"), n.get("x-enum-descriptions")
		if enum == nil || enum.kind != '[' || len(enum.items) == 0 {
			return errors.New("a named string type must be an enum with at least one value")
		}
		seen := map[string]bool{}
		for _, v := range enum.items {
			if v.kind != '"' || !tagValueRe.MatchString(v.str) || seen[v.str] {
				return fmt.Errorf("enum value %q must be a unique lower-case name", v.str)
			}
			seen[v.str] = true
			d, err := descs.stringAt(t.Name+" x-enum-descriptions", v.str, true)
			if err != nil {
				return err
			}
			t.Values = append(t.Values, EnumValue{Value: v.str, Description: d})
		}
		if descs != nil && len(descs.members) != len(enum.items) {
			return errors.New("x-enum-descriptions has keys that are not enum values")
		}
		return nil
	case n.get("type") != nil && n.get("type").str == "object":
		if err := n.onlyKeys(t.Name, "$schema", "$id", "title", "description", "type", "properties", "required"); err != nil {
			return err
		}
		t.Kind = KindObject
		props := n.get("properties")
		if props == nil || props.kind != '{' {
			return errors.New("an object type needs properties (use {} for none)")
		}
		required := map[string]bool{}
		if r := n.get("required"); r != nil {
			for _, it := range r.items {
				if props.get(it.str) == nil {
					return fmt.Errorf("required member %q is not a property", it.str)
				}
				required[it.str] = true
			}
		}
		for _, p := range props.members {
			f, err := l.field(t.Name, p.key, p.val, required[p.key], "")
			if err != nil {
				return err
			}
			t.Fields = append(t.Fields, f)
		}
		return nil
	default:
		return errors.New("a schema file must be an object type, a string enum, or an x-union")
	}
}

func (l *loader) field(owner, name string, schema *node, required bool, fallbackDesc string) (*Field, error) {
	where := owner + "." + name
	if !wireNameRe.MatchString(name) {
		return nil, fmt.Errorf("%s: member names are snake_case", where)
	}
	desc, err := schema.stringAt(where, "description", false)
	if err != nil {
		return nil, err
	}
	if desc == "" {
		desc = fallbackDesc
	}
	ref, err := l.ref(where, schema)
	if err != nil {
		return nil, err
	}
	if desc == "" && ref.Kind != RefNamed {
		return nil, fmt.Errorf("%s: needs a description", where)
	}
	if ref.Kind == RefNamed && ref.Named.Kind == KindUnion && !required {
		return nil, fmt.Errorf("%s: a union member must be required", where)
	}
	return &Field{JSONName: name, Description: desc, Required: required, Ref: ref, Schema: schema}, nil
}

// ref reads the schema of a field, an array item or a map value.
func (l *loader) ref(where string, s *node) (*TypeRef, error) {
	if s == nil || s.kind != '{' {
		return nil, fmt.Errorf("%s: schema must be an object", where)
	}
	if r := s.get("$ref"); r != nil {
		if err := s.onlyKeys(where, "$ref", "description"); err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(path.Base(r.str), ".json")
		if r.str != name+".json" && r.str != "schemas/"+name+".json" {
			return nil, fmt.Errorf("%s: $ref %q must name a schema file (X.json or schemas/X.json)", where, r.str)
		}
		t := l.m.byName[name]
		if t == nil || t.File == "" {
			return nil, fmt.Errorf("%s: $ref %q has no schema file", where, r.str)
		}
		return &TypeRef{Kind: RefNamed, Named: t}, nil
	}
	typ, err := s.stringAt(where, "type", true)
	if err != nil {
		return nil, err
	}
	ref := &TypeRef{}
	allowed := []string{"type", "description"}
	switch typ {
	case "string":
		ref.Kind = RefString
		if f, _ := s.stringAt(where, "format", false); f != "" {
			if f != "date-time" {
				return nil, fmt.Errorf("%s: unsupported string format %q", where, f)
			}
			ref.Kind = RefDateTime
			allowed = append(allowed, "format")
		} else {
			allowed = append(allowed, "minLength", "maxLength")
		}
	case "integer":
		ref.Kind = RefInt
		allowed = append(allowed, "minimum", "maximum")
	case "boolean":
		ref.Kind = RefBool
	case "number":
		ref.Kind = RefNumber
		allowed = append(allowed, "minimum", "maximum")
	case "array":
		ref.Kind = RefArray
		allowed = append(allowed, "items", "minItems", "maxItems", "x-page-items")
		if v := s.get("x-page-items"); v != nil {
			if v.kind != 't' {
				return nil, fmt.Errorf("%s: x-page-items must be true when present", where)
			}
			ref.PageItems = true
		}
		if ref.Elem, err = l.ref(where+"[]", s.get("items")); err != nil {
			return nil, err
		}
		if ref.Elem.Kind == RefArray || ref.Elem.Kind == RefMap || (ref.Elem.Kind == RefNamed && ref.Elem.Named.Kind == KindUnion) {
			return nil, fmt.Errorf("%s: array items must be a primitive or a named object or enum", where)
		}
	case "object":
		ref.Kind = RefMap
		allowed = append(allowed, "additionalProperties")
		if ref.Elem, err = l.ref(where+"{}", s.get("additionalProperties")); err != nil {
			return nil, fmt.Errorf("%s: an inline object must be a map with additionalProperties (name other objects in a schema file): %w", where, err)
		}
		switch ref.Elem.Kind {
		case RefString, RefInt, RefBool:
		case RefNumber, RefDateTime, RefArray, RefMap, RefNamed:
			return nil, fmt.Errorf("%s: map values must be string, integer or boolean", where)
		}
	default:
		return nil, fmt.Errorf("%s: unsupported type %q", where, typ)
	}
	if err := s.onlyKeys(where, allowed...); err != nil {
		return nil, err
	}
	for key, dst := range map[string]**int64{
		"minLength": &ref.MinLength, "maxLength": &ref.MaxLength, "minimum": &ref.Minimum, "maximum": &ref.Maximum,
		"minItems": &ref.MinItems, "maxItems": &ref.MaxItems,
	} {
		v, ok, err := s.intAt(where, key)
		if err != nil {
			return nil, err
		}
		if ok {
			*dst = &v
		}
	}
	return ref, nil
}

func (l *loader) loadRoot(root *node) error {
	if err := root.onlyKeys("openrpc.json", "openrpc", "info", "x-framing", "x-permissions", "x-close-codes", "x-constants", "x-topics", "methods", "components"); err != nil {
		return err
	}
	if v, _ := root.stringAt("openrpc.json", "openrpc", true); !strings.HasPrefix(v, "1.3.") {
		return fmt.Errorf("openrpc.json: openrpc %q: only OpenRPC 1.3 is supported", v)
	}
	info := root.get("info")
	var err error
	m := l.m
	if m.Title, err = info.stringAt("info", "title", true); err != nil {
		return err
	}
	if m.Version, err = info.stringAt("info", "version", true); err != nil {
		return err
	}
	if m.Description, err = info.stringAt("info", "description", true); err != nil {
		return err
	}
	sub := minorRe.FindStringSubmatch(m.Version)
	if m.Title != "plumb.v1" || sub == nil {
		return fmt.Errorf("info: title must be plumb.v1 and version 1.<minor>.<patch>, got %s %s", m.Title, m.Version)
	}
	m.Protocol = m.Title + "." + sub[1]
	if err := l.loadFraming(root.get("x-framing")); err != nil {
		return err
	}
	for _, p := range root.get("x-permissions").items {
		perm := Permission{}
		if perm.Name, err = p.stringAt("x-permissions", "name", true); err != nil {
			return err
		}
		if perm.Description, err = p.stringAt("x-permissions", "description", true); err != nil {
			return err
		}
		m.Permissions = append(m.Permissions, perm)
	}
	for _, c := range root.get("x-close-codes").items {
		cc := CloseCode{}
		code, ok, err := c.intAt("x-close-codes", "code")
		if err != nil {
			return err
		}
		if !ok || code < 4000 || code > 4999 {
			return errors.New("x-close-codes: code must be 4000-4999")
		}
		cc.Code = code
		if cc.Name, err = c.stringAt("x-close-codes", "name", true); err != nil {
			return err
		}
		if cc.Description, err = c.stringAt("x-close-codes", "description", true); err != nil {
			return err
		}
		m.CloseCodes = append(m.CloseCodes, cc)
	}
	if err := l.loadConstants(root.get("x-constants")); err != nil {
		return err
	}
	if err := l.loadErrors(root.get("components")); err != nil {
		return err
	}
	for _, tn := range root.get("x-topics").items {
		t, err := l.loadTopic(tn)
		if err != nil {
			return err
		}
		m.Topics = append(m.Topics, t)
	}
	methods := root.get("methods")
	if methods == nil || len(methods.items) == 0 {
		return errors.New("openrpc.json: no methods")
	}
	for _, mn := range methods.items {
		meth, err := l.loadMethod(mn)
		if err != nil {
			return err
		}
		m.Methods = append(m.Methods, meth)
	}
	return nil
}

func (l *loader) loadFraming(n *node) error {
	if n == nil {
		return errors.New("openrpc.json: missing x-framing")
	}
	if err := n.onlyKeys("x-framing", framingKeys...); err != nil {
		return err
	}
	f := &l.m.Framing
	var err error
	if f.Subprotocol, err = n.stringAt("x-framing", "subprotocol", true); err != nil {
		return err
	}
	if f.Path, err = n.stringAt("x-framing", "path", true); err != nil {
		return err
	}
	if f.RequestID, err = n.stringAt("x-framing", "request_id", true); err != nil {
		return err
	}
	if f.RequestID != "string" {
		return errors.New("x-framing: request_id must be \"string\"")
	}
	for key, dst := range map[string]*int64{
		"max_text_frame_bytes": &f.MaxTextFrameBytes, "stream_header_bytes": &f.StreamHeaderBytes,
		"max_stream_chunk_bytes": &f.MaxStreamChunkBytes, "handshake_timeout_ms": &f.HandshakeTimeoutMS,
		"heartbeat_interval_ms": &f.HeartbeatIntervalMS,
	} {
		v, ok, err := n.intAt("x-framing", key)
		if err != nil {
			return err
		}
		if !ok || v <= 0 {
			return fmt.Errorf("x-framing: %s must be a positive integer", key)
		}
		*dst = v
	}
	return nil
}

// loadConstants reads x-constants: named string values that both ends of the protocol must agree on, such as the
// trust notice every knowledge result carries or the client name of the MCP bridge. Each target emits them.
func (l *loader) loadConstants(n *node) error {
	if n == nil {
		return nil
	}
	if n.kind != '[' {
		return errors.New("x-constants must be an array")
	}
	seen := map[string]bool{}
	for _, c := range n.items {
		k := Constant{}
		var err error
		if k.Name, err = c.stringAt("x-constants", "name", true); err != nil {
			return err
		}
		where := "x-constants." + k.Name
		if err := c.onlyKeys(where, "name", "value", "description"); err != nil {
			return err
		}
		if !wireNameRe.MatchString(k.Name) || strings.HasPrefix(k.Name, "_") || seen[k.Name] {
			return fmt.Errorf("%s: constant names are unique snake_case names", where)
		}
		seen[k.Name] = true
		if k.Value, err = c.stringAt(where, "value", true); err != nil {
			return err
		}
		if k.Description, err = c.stringAt(where, "description", true); err != nil {
			return err
		}
		l.m.Constants = append(l.m.Constants, k)
	}
	return nil
}

func (l *loader) loadErrors(components *node) error {
	errs := components.get("errors")
	if errs == nil || len(errs.members) == 0 {
		return errors.New("openrpc.json: components.errors is empty")
	}
	for _, e := range errs.members {
		where := "components.errors." + e.key
		if err := e.val.onlyKeys(where, "code", "message", "x-data"); err != nil {
			return err
		}
		code, ok, err := e.val.intAt(where, "code")
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%s: needs an integer code", where)
		}
		msg, err := e.val.stringAt(where, "message", true)
		if err != nil {
			return err
		}
		ec := ErrorCode{Name: e.key, Code: code, Message: msg}
		if d := e.val.get("x-data"); d != nil {
			r, err := l.ref(where+".x-data", d)
			if err != nil {
				return err
			}
			if r.Kind != RefNamed || r.Named.Kind != KindObject {
				return fmt.Errorf("%s: x-data must name an object schema", where)
			}
			ec.Data = r.Named
		}
		if !typeNameRe.MatchString(ec.Name) {
			return fmt.Errorf("%s: error names are PascalCase", where)
		}
		l.m.ErrorCodes = append(l.m.ErrorCodes, ec)
	}
	return nil
}

func (l *loader) namedObject(where string, n *node) (*Type, error) {
	r, err := l.ref(where, n)
	if err != nil {
		return nil, err
	}
	if r.Kind != RefNamed || r.Named.Kind != KindObject {
		return nil, fmt.Errorf("%s: must be a $ref to an object schema", where)
	}
	return r.Named, nil
}

func (l *loader) loadTopic(n *node) (*Topic, error) {
	t := &Topic{}
	var err error
	if t.Name, err = n.stringAt("x-topics", "name", true); err != nil {
		return nil, err
	}
	where := "x-topics." + t.Name
	if err := n.onlyKeys(where, "name", "description", "x-permission", "x-visibility", "x-area", "params", "snapshot", "events"); err != nil {
		return nil, err
	}
	if t.Description, err = n.stringAt(where, "description", true); err != nil {
		return nil, err
	}
	if t.Permission, err = n.stringAt(where, "x-permission", true); err != nil {
		return nil, err
	}
	if t.Visibility, err = n.stringAt(where, "x-visibility", true); err != nil {
		return nil, err
	}
	if t.Area, err = n.stringAt(where, "x-area", true); err != nil {
		return nil, err
	}
	if t.Params, err = l.namedObject(where+".params", n.get("params")); err != nil {
		return nil, err
	}
	if t.Snapshot, err = l.namedObject(where+".snapshot", n.get("snapshot")); err != nil {
		return nil, err
	}
	events := n.get("events")
	if events == nil || len(events.items) == 0 {
		return nil, fmt.Errorf("%s: a topic needs at least one event kind", where)
	}
	for _, e := range events.items {
		ev := TopicEvent{}
		if ev.Kind, err = e.stringAt(where+".events", "kind", true); err != nil {
			return nil, err
		}
		if !eventKindRe.MatchString(ev.Kind) {
			return nil, fmt.Errorf("%s: event kind %q must end in a version (.v1) and read <noun>.<verb>.v<N> (S21)", where, ev.Kind)
		}
		if e.get("schema") == nil {
			return nil, fmt.Errorf("%s: event kind %s needs a schema (S21)", where, ev.Kind)
		}
		if ev.Data, err = l.namedObject(where+".events."+ev.Kind, e.get("schema")); err != nil {
			return nil, err
		}
		t.Events = append(t.Events, ev)
	}
	return t, nil
}

func (l *loader) loadMethod(n *node) (*Method, error) {
	m := &Method{}
	var err error
	if m.Name, err = n.stringAt("methods", "name", true); err != nil {
		return nil, err
	}
	where := "method " + m.Name
	if err := n.onlyKeys(where, "name", "summary", "description", "paramStructure", "params", "result",
		"x-direction", "x-permission", "x-human-only", "x-idempotent", "x-stream", "x-topic", "x-mcp-tool", "x-visibility", "x-area"); err != nil {
		return nil, err
	}
	if !methodNameRe.MatchString(m.Name) {
		return nil, fmt.Errorf("%s: method names are <area>.<verb> or $/<verb>", where)
	}
	if m.Summary, err = n.stringAt(where, "summary", true); err != nil {
		return nil, err
	}
	if m.Description, err = n.stringAt(where, "description", false); err != nil {
		return nil, err
	}
	if ps, _ := n.stringAt(where, "paramStructure", true); ps != "by-name" {
		return nil, fmt.Errorf("%s: paramStructure must be by-name", where)
	}
	for key, dst := range map[string]*string{"x-direction": &m.Direction, "x-permission": &m.Permission, "x-visibility": &m.Visibility, "x-area": &m.Area} {
		if *dst, err = n.stringAt(where, key, true); err != nil {
			return nil, err
		}
	}
	for key, dst := range map[string]*bool{"x-human-only": &m.HumanOnly, "x-idempotent": &m.Idempotent, "x-stream": &m.Stream} {
		if *dst, err = n.boolAt(where, key); err != nil {
			return nil, err
		}
	}
	if m.Topic, err = n.stringAt(where, "x-topic", false); err != nil {
		return nil, err
	}
	if m.MCPTool, err = n.stringAt(where, "x-mcp-tool", false); err != nil {
		return nil, err
	}
	params := &Type{Name: m.GoName() + "Params", Kind: KindObject, Description: "Params of " + m.Name + ": " + m.Summary}
	for _, p := range n.get("params").items {
		if err := p.onlyKeys(where+" params", "name", "description", "required", "schema"); err != nil {
			return nil, err
		}
		name, err := p.stringAt(where+" params", "name", true)
		if err != nil {
			return nil, err
		}
		req, err := p.boolAt(where+" param "+name, "required")
		if err != nil {
			return nil, err
		}
		desc, err := p.stringAt(where+" param "+name, "description", false)
		if err != nil {
			return nil, err
		}
		f, err := l.field(params.Name, name, p.get("schema"), req, desc)
		if err != nil {
			return nil, err
		}
		params.Fields = append(params.Fields, f)
	}
	if err := l.add(params); err != nil {
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	m.Params = params
	if r := n.get("result"); r != nil {
		if err := r.onlyKeys(where+" result", "name", "schema"); err != nil {
			return nil, err
		}
		if m.ResultName, err = r.stringAt(where+" result", "name", true); err != nil {
			return nil, err
		}
		if m.Result, err = l.namedObject(where+" result", r.get("schema")); err != nil {
			return nil, err
		}
	} else {
		m.Notification = true
	}
	return m, nil
}

// resolveUnions derives each union's variants from x-topics and checks that its oneOf lists the same types.
func (l *loader) resolveUnions() error {
	for _, t := range l.m.Types {
		if t.Kind != KindUnion {
			continue
		}
		u := t.Union
		switch u.From {
		case "topics.params":
			for _, tp := range l.m.Topics {
				u.Variants = append(u.Variants, Variant{Tag: tp.Name, Type: tp.Params})
			}
		case "topics.snapshot":
			for _, tp := range l.m.Topics {
				u.Variants = append(u.Variants, Variant{Tag: tp.Name, Type: tp.Snapshot})
			}
		case "events.data":
			for _, tp := range l.m.Topics {
				for _, ev := range tp.Events {
					u.Variants = append(u.Variants, Variant{Tag: ev.Kind, Type: ev.Data})
				}
			}
		case "":
			if err := l.listedVariants(t); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: x-union.from %q must be topics.params, topics.snapshot or events.data", t.File, u.From)
		}
		if len(u.Variants) == 0 {
			return fmt.Errorf("%s: the union has no variants", t.File)
		}
		var derived, listed []string
		for _, v := range u.Variants {
			if !slices.Contains(derived, v.Type.Name) {
				derived = append(derived, v.Type.Name)
			}
		}
		for _, o := range t.Schema.get("oneOf").items {
			r, err := l.namedObject(t.File+" oneOf", o)
			if err != nil {
				return err
			}
			listed = append(listed, r.Name)
		}
		if !slices.Equal(derived, listed) {
			return fmt.Errorf("%s: oneOf lists %v but the variants give %v (distinct types, same order)", t.File, listed, derived)
		}
	}
	return nil
}

// listedVariants reads x-union.variants: [{tag, schema: {$ref}}], one entry per tag; several tags may share a type.
func (l *loader) listedVariants(t *Type) error {
	where := t.File + " x-union.variants"
	seen := map[string]bool{}
	for _, v := range t.Schema.get("x-union").get("variants").items {
		if err := v.onlyKeys(where, "tag", "schema"); err != nil {
			return err
		}
		tag, err := v.stringAt(where, "tag", true)
		if err != nil {
			return err
		}
		if !tagValueRe.MatchString(tag) || seen[tag] {
			return fmt.Errorf("%s: tag %q must be a unique lower-case name", where, tag)
		}
		seen[tag] = true
		vt, err := l.namedObject(where+"."+tag, v.get("schema"))
		if err != nil {
			return err
		}
		t.Union.Variants = append(t.Union.Variants, Variant{Tag: tag, Type: vt})
	}
	return nil
}

func (l *loader) check() error {
	m := l.m
	perms := map[string]bool{}
	for _, p := range m.Permissions {
		perms[p.Name] = true
	}
	topics := map[string]*Topic{}
	kinds := map[string]bool{}
	for _, t := range m.Topics {
		if topics[t.Name] != nil || !tagValueRe.MatchString(t.Name) {
			return fmt.Errorf("x-topics: topic %q is duplicated or badly named", t.Name)
		}
		topics[t.Name] = t
		if !perms[t.Permission] || !slices.Contains(visibilities, t.Visibility) {
			return fmt.Errorf("x-topics.%s: unknown permission %q or visibility %q", t.Name, t.Permission, t.Visibility)
		}
		for _, e := range t.Events {
			if kinds[e.Kind] {
				return fmt.Errorf("x-topics.%s: event kind %s is used twice", t.Name, e.Kind)
			}
			kinds[e.Kind] = true
		}
	}
	names := map[string]bool{}
	tools := map[string]bool{}
	for _, meth := range m.Methods {
		where := "method " + meth.Name
		if names[meth.Name] {
			return fmt.Errorf("%s: defined twice", where)
		}
		names[meth.Name] = true
		if !slices.Contains(directions, meth.Direction) || !slices.Contains(visibilities, meth.Visibility) || !perms[meth.Permission] {
			return fmt.Errorf("%s: bad x-direction %q, x-visibility %q or x-permission %q", where, meth.Direction, meth.Visibility, meth.Permission)
		}
		if meth.Direction == "server" && !meth.Notification {
			return fmt.Errorf("%s: the server sends only notifications (AM1 5.3)", where)
		}
		if meth.Topic != "" && topics[meth.Topic] == nil {
			return fmt.Errorf("%s: x-topic %q is not in x-topics", where, meth.Topic)
		}
		if meth.Permission == "repo:triage" && !meth.HumanOnly {
			return fmt.Errorf("%s: x-permission repo:triage changes truth, so x-human-only must be true (never-break rule 5)", where)
		}
		if meth.HumanOnly && meth.MCPTool != "" {
			return fmt.Errorf("%s: a human-only method cannot be an MCP tool (x-mcp-tool %q, never-break rule 5)", where, meth.MCPTool)
		}
		if meth.MCPTool != "" {
			if !mcpToolRe.MatchString(meth.MCPTool) || tools[meth.MCPTool] || meth.Notification || meth.Direction != "client" {
				return fmt.Errorf("%s: x-mcp-tool %q must be a unique snake_case name on a client request", where, meth.MCPTool)
			}
			tools[meth.MCPTool] = true
		}
		if meth.Idempotent && meth.Notification {
			return fmt.Errorf("%s: a notification cannot be idempotent-keyed", where)
		}
		if err := checkArea(meth, topics); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		if !meth.Notification && meth.Direction == "client" {
			last := meth.Params.Fields[len(meth.Params.Fields)-1]
			isMeta := last.JSONName == "_meta" && last.Ref.Kind == RefNamed
			switch {
			case meth.Idempotent && (!isMeta || !last.Required || last.Ref.Named.Name != writeMetaType):
				return fmt.Errorf("%s: an idempotent write's last param must be the required _meta (%s.json), which requires idempotency_key (AM1 5.4, S20)", where, writeMetaType)
			case !meth.Idempotent && (!isMeta || last.Required || last.Ref.Named.Name != requestMetaType):
				return fmt.Errorf("%s: a request's last param must be the optional _meta (%s.json, AM1 5.4)", where, requestMetaType)
			}
		}
		if err := checkPaging(meth); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
	}
	for _, t := range m.Topics {
		if !slices.Contains(areas, t.Area) {
			return fmt.Errorf("x-topics.%s: x-area %q must be one of %v", t.Name, t.Area, areas)
		}
	}
	if err := checkWriteMeta(m); err != nil {
		return err
	}
	if err := checkPageItemsPlacement(m); err != nil {
		return err
	}
	for _, t := range m.Types {
		if t.Kind != KindObject {
			continue
		}
		seen := map[string]bool{}
		unions := 0
		for _, f := range t.Fields {
			if seen[f.JSONName] {
				return fmt.Errorf("%s: member %s is duplicated", t.Name, f.JSONName)
			}
			seen[f.JSONName] = true
			if f.Ref.Kind == RefNamed && f.Ref.Named.Kind == KindUnion {
				unions++
			}
		}
		if unions > 1 {
			return fmt.Errorf("%s: at most one union member per object", t.Name)
		}
		uf, tag := t.UnionField()
		if uf == nil {
			continue
		}
		u := uf.Ref.Named.Union
		if tag == nil || !tag.Required || tag.Ref.Kind != RefNamed || tag.Ref.Named.Kind != KindEnum || tag.Ref.Named.Open {
			return fmt.Errorf("%s: union member %s needs a required sibling %q of a closed enum type", t.Name, uf.JSONName, u.Tag)
		}
		var want, got []string
		for _, v := range u.Variants {
			want = append(want, v.Tag)
		}
		for _, v := range tag.Ref.Named.Values {
			got = append(got, v.Value)
		}
		if u.TagType != nil && u.TagType != tag.Ref.Named {
			return fmt.Errorf("%s: union %s is tagged by two enum types", t.Name, uf.Ref.Named.Name)
		}
		u.TagType = tag.Ref.Named
		if !slices.Equal(want, got) {
			return fmt.Errorf("%s: enum %s lists %v but the union %s has tags %v (same order)", t.Name, tag.Ref.Named.Name, got, uf.Ref.Named.Name, want)
		}
	}
	for _, t := range m.Types {
		if t.Kind == KindUnion && t.Union.TagType == nil {
			return fmt.Errorf("%s: no object holds the union with its tag member", t.File)
		}
	}
	return checkCycles(m)
}

// checkArea enforces the per-area rules: every method names its area; the ops of the app areas (everything but
// session, system and account) are client requests that are either reads (repo:read, the result carries _meta,
// AM1 5.4) or idempotent writes; a write permission implies an idempotent write; demo ops are idempotent and
// never public (S19, S20).
func checkArea(meth *Method, topics map[string]*Topic) error {
	if !slices.Contains(areas, meth.Area) {
		return fmt.Errorf("x-area %q must be one of %v", meth.Area, areas)
	}
	if meth.Topic != "" {
		if tp := topics[meth.Topic]; tp != nil && meth.Result != tp.Snapshot {
			return fmt.Errorf("x-topic %s: the result %s must be the topic's snapshot %s", meth.Topic, typeName(meth.Result), tp.Snapshot.Name)
		}
	}
	if slices.Contains(writePerms, meth.Permission) && !meth.Idempotent {
		return fmt.Errorf("x-permission %s is a write permission, so x-idempotent must be true (S20)", meth.Permission)
	}
	if slices.Contains(coreAreas, meth.Area) {
		return nil
	}
	if meth.Notification || meth.Direction != "client" {
		return fmt.Errorf("area %s holds only client requests", meth.Area)
	}
	if meth.Area == "demo" {
		if meth.Visibility == "public" {
			return errors.New("a demo op can never be x-visibility public (S19)")
		}
		if !meth.Idempotent {
			return errors.New("a demo op is an idempotent write: x-idempotent must be true (S20)")
		}
		return nil
	}
	if meth.Idempotent {
		return nil
	}
	if meth.Permission != "repo:read" {
		return fmt.Errorf("a read in area %s needs x-permission repo:read, got %s (writes set x-idempotent)", meth.Area, meth.Permission)
	}
	for _, f := range meth.Result.Fields {
		if f.JSONName == "_meta" && f.Required && f.Ref.Kind == RefNamed && f.Ref.Named.Name == "ResultMeta" {
			return nil
		}
	}
	return fmt.Errorf("a read's result %s needs the required member _meta (ResultMeta.json, AM1 5.4)", meth.Result.Name)
}

func typeName(t *Type) string {
	if t == nil {
		return "(none)"
	}
	return t.Name
}

// checkPaging enforces S9: a result with an x-page-items array is a page, so the method takes an optional opaque
// string cursor and an optional bounded limit (0 = the default), and the result carries next_cursor, absent at
// the end. A method that takes a cursor or limit must return a page.
func checkPaging(meth *Method) error {
	if meth.Result == nil {
		return nil
	}
	var items []string
	var next *Field
	for _, f := range meth.Result.Fields {
		if f.Ref.Kind == RefArray && f.Ref.PageItems {
			items = append(items, f.JSONName)
		}
		if f.JSONName == "next_cursor" {
			next = f
		}
	}
	var cursor, limit *Field
	for _, f := range meth.Params.Fields {
		switch f.JSONName {
		case "cursor":
			cursor = f
		case "limit":
			limit = f
		}
	}
	if len(items) == 0 {
		if slices.Contains(coreAreas, meth.Area) {
			return nil
		}
		if cursor != nil {
			return fmt.Errorf("takes a cursor but its result %s has no x-page-items array (S9)", meth.Result.Name)
		}
		// A limit without a cursor is a ranked top N (search), not a page: it must still be bounded (S10).
		if limit != nil && (limit.Required || limit.Ref.Kind != RefInt || limit.Ref.Maximum == nil) {
			return errors.New("takes a limit without a page, so the limit must be an optional bounded integer, a top N (S10)")
		}
		return nil
	}
	if len(items) > 1 {
		return fmt.Errorf("result %s has more than one x-page-items array %v (S9)", meth.Result.Name, items)
	}
	if cursor == nil || cursor.Required || cursor.Ref.Kind != RefString {
		return fmt.Errorf("result %s.%s is a page, so the params need an optional string cursor (S9)", meth.Result.Name, items[0])
	}
	if limit == nil || limit.Required || limit.Ref.Kind != RefInt || limit.Ref.Maximum == nil || limit.Ref.Minimum == nil || *limit.Ref.Minimum != 0 {
		return fmt.Errorf("result %s.%s is a page, so the params need an optional integer limit with minimum 0 (the default) and a maximum (S9, S10)", meth.Result.Name, items[0])
	}
	if next == nil || next.Required || next.Ref.Kind != RefString {
		return fmt.Errorf("result %s.%s is a page, so the result needs an optional string next_cursor, absent at the end (S9)", meth.Result.Name, items[0])
	}
	return nil
}

// checkWriteMeta requires WriteMeta, when used, to be RequestMeta with idempotency_key required and non-empty.
func checkWriteMeta(m *Model) error {
	wm, rm := m.byName[writeMetaType], m.byName[requestMetaType]
	if wm == nil {
		return nil
	}
	if rm == nil || wm.Kind != KindObject || len(wm.Fields) != len(rm.Fields) {
		return fmt.Errorf("%s must have the members of %s", writeMetaType, requestMetaType)
	}
	for i, f := range wm.Fields {
		r := rm.Fields[i]
		want := f.JSONName == "idempotency_key"
		if f.JSONName != r.JSONName || f.Ref.Kind != r.Ref.Kind || f.Required != want {
			return fmt.Errorf("%s must have the members of %s in order, with only idempotency_key required", writeMetaType, requestMetaType)
		}
		if want && (f.Ref.MinLength == nil || *f.Ref.MinLength < 1) {
			return fmt.Errorf("%s.idempotency_key needs minLength 1", writeMetaType)
		}
	}
	return nil
}

// checkPageItemsPlacement allows x-page-items only on a member of a method result.
func checkPageItemsPlacement(m *Model) error {
	results := map[*Type]bool{}
	for _, meth := range m.Methods {
		if meth.Result != nil {
			results[meth.Result] = true
		}
	}
	for _, t := range m.Types {
		for _, f := range t.Fields {
			if f.Ref.Kind == RefArray && f.Ref.PageItems && !results[t] {
				return fmt.Errorf("%s.%s: x-page-items marks a page, so it belongs only on a method result", t.Name, f.JSONName)
			}
		}
	}
	return nil
}

// checkCycles walks the type graph along members that are stored inline (a named object or union, not inside an
// array or a map). A cycle on that graph must pass through a union, whose Go form is an interface; the union is
// then marked Indirect, so Swift boxes it. A cycle through objects only would be an infinitely large value.
func checkCycles(m *Model) error {
	next := func(t *Type) []*Type {
		var out []*Type
		switch t.Kind {
		case KindObject:
			for _, f := range t.Fields {
				if f.Ref.Kind == RefNamed && f.Ref.Named.Kind != KindEnum {
					out = append(out, f.Ref.Named)
				}
			}
		case KindUnion:
			for _, v := range t.Union.Variants {
				out = append(out, v.Type)
			}
		case KindEnum:
		}
		return out
	}
	for _, start := range m.Types {
		if start.Kind == KindEnum {
			continue
		}
		// Depth-first search for a path from start back to start.
		type frame struct {
			t    *Type
			path []*Type
		}
		seen := map[*Type]bool{}
		stack := []frame{{start, []*Type{start}}}
		for len(stack) > 0 {
			fr := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, n := range next(fr.t) {
				if n == start {
					if start.Kind != KindUnion && !slices.ContainsFunc(fr.path, func(t *Type) bool { return t.Kind == KindUnion }) {
						return fmt.Errorf("%s: contains itself through inline members only; put the recursion inside an array or a union", start.Name)
					}
					if start.Kind == KindUnion {
						start.Union.Indirect = true
					}
					continue
				}
				if !seen[n] {
					seen[n] = true
					stack = append(stack, frame{n, append(slices.Clone(fr.path), n)})
				}
			}
		}
	}
	return nil
}
