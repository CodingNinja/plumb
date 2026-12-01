package config

import (
	"bytes"
	"regexp"
)

var envLine = regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_.]*)[ \t]*=`)

// parseEnv lists the variable names of a ".env.example" file. It never keeps
// a value: even an example file may carry one that was real once.
func parseEnv(src []byte) *Node {
	root := &Node{Kind: Mapping}
	pos := 0
	for _, line := range bytes.SplitAfter(src, []byte("\n")) {
		start := pos
		pos += len(line)
		m := envLine.FindSubmatchIndex(line)
		if m == nil {
			continue
		}
		end := start + len(bytes.TrimRight(line, "\r\n \t"))
		root.Entries = append(root.Entries, Entry{
			Key: string(line[m[2]:m[3]]), Start: start + m[2], End: end, Value: &Node{Kind: Scalar},
		})
	}
	return root
}
