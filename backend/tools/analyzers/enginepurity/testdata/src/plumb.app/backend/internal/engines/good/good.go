package good

import (
	"slices"
	"strings"
)

// Upper is a pure function of its inputs.
func Upper(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToUpper(s)
	}
	slices.Sort(out)
	return out
}
