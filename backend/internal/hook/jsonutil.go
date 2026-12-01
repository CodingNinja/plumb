package hook

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// quote returns s as a JSON string literal.
func quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// hasMember reports whether the top-level JSON object in data has a member called name.
func hasMember(data []byte, name string) bool {
	var m map[string]jsontext.Value
	return json.Unmarshal(data, &m) == nil && m[name] != nil
}
