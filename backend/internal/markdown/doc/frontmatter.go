package doc

// FrontmatterFormat is the syntax of a front matter block.
type FrontmatterFormat string

// Front matter formats (APP_DESIGN §10.3).
const (
	FrontmatterYAML FrontmatterFormat = "yaml" // between --- fences
	FrontmatterTOML FrontmatterFormat = "toml" // between +++ fences
)

// FrontmatterFormats lists every FrontmatterFormat.
func FrontmatterFormats() []FrontmatterFormat {
	return []FrontmatterFormat{FrontmatterYAML, FrontmatterTOML}
}

// Validate reports whether f is a known format.
func (f FrontmatterFormat) Validate() error {
	return CheckEnum("frontmatter format", f, FrontmatterFormats())
}

// Frontmatter is a document's front matter. Fields keep source order and
// every key, recognised or not (unknown keys stay searchable).
type Frontmatter struct {
	Format FrontmatterFormat `json:"format"`
	// Range spans the block, fences included.
	Range  SourceRange `json:"range"`
	Fields []Field     `json:"fields"`
}

// Lookup returns the top-level field named key.
func (f *Frontmatter) Lookup(key string) (Value, bool) {
	if f == nil {
		return Value{}, false
	}
	return lookup(f.Fields, key)
}

func lookup(fields []Field, key string) (Value, bool) {
	for _, fl := range fields {
		if fl.Key == key {
			return fl.Value, true
		}
	}
	return Value{}, false
}

// Field is one key and its value, in source order.
type Field struct {
	Key   string `json:"key"`
	Value Value  `json:"value"`
	// Line is the 1-based original line of the key.
	Line int `json:"line"`
}

// ValueKind is the type of a front matter value.
type ValueKind string

// Value kinds. Scalars keep their canonical text in Value.Text; consumers
// convert (for example a date to a time) where they need it.
const (
	ValueNull     ValueKind = "null"
	ValueBool     ValueKind = "bool"
	ValueInt      ValueKind = "int"
	ValueFloat    ValueKind = "float"
	ValueString   ValueKind = "string"
	ValueDateTime ValueKind = "datetime" // a TOML date/time or a YAML timestamp, as written
	ValueList     ValueKind = "list"
	ValueMap      ValueKind = "map"
)

// ValueKinds lists every ValueKind.
func ValueKinds() []ValueKind {
	return []ValueKind{ValueNull, ValueBool, ValueInt, ValueFloat, ValueString, ValueDateTime, ValueList, ValueMap}
}

// Validate reports whether k is a known value kind.
func (k ValueKind) Validate() error { return CheckEnum("value kind", k, ValueKinds()) }

// Value is a front matter value: a scalar (Text), a list (Items) or a map
// (Fields, in source order). Maps are slices so output is deterministic.
type Value struct {
	Kind   ValueKind `json:"kind"`
	Text   string    `json:"text"`
	Items  []Value   `json:"items"`
	Fields []Field   `json:"fields"`
}

// Lookup returns the field named key of a map value.
func (v *Value) Lookup(key string) (Value, bool) { return lookup(v.Fields, key) }
