package frontmatter

import (
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/toml"
)

func parseTOML(content []byte) ([]doc.Field, error) {
	root, err := toml.Parse(content)
	if err != nil {
		return nil, err
	}
	return convertFields(root.Fields), nil
}

func convertFields(fs []toml.Field) []doc.Field {
	out := make([]doc.Field, len(fs))
	for i := range fs {
		f := &fs[i]
		out[i] = doc.Field{Key: f.Key, Value: convertValue(&f.Value), Line: f.Line + lineOffset}
	}
	return out
}

func convertValue(v *toml.Value) doc.Value {
	out := doc.Value{Text: v.Text, Items: []doc.Value{}, Fields: []doc.Field{}}
	switch v.Kind {
	case toml.String:
		out.Kind = doc.ValueString
	case toml.Integer:
		out.Kind = doc.ValueInt
	case toml.Float:
		out.Kind = doc.ValueFloat
	case toml.Bool:
		out.Kind = doc.ValueBool
	case toml.DateTime:
		out.Kind = doc.ValueDateTime
	case toml.Array:
		out.Kind = doc.ValueList
		for i := range v.Items {
			out.Items = append(out.Items, convertValue(&v.Items[i]))
		}
	case toml.Table:
		out.Kind = doc.ValueMap
		out.Fields = convertFields(v.Fields)
	}
	return out
}
