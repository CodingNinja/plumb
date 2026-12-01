package mermaid

import (
	"regexp"
	"strings"
)

// Block and housekeeping keywords of a sequence diagram that name no participant.
var seqSkip = map[string]bool{
	"autonumber": true, "loop": true, "alt": true, "else": true, "opt": true, "par": true,
	"and": true, "end": true, "rect": true, "critical": true, "option": true, "break": true,
	"box": true, "title": true, "note": true, "links": true, "link": true, "properties": true,
	"details": true, "accdescr": true, "acctitle": true,
}

var (
	seqDecl = regexp.MustCompile(`^(?:create[ \t]+)?(?:participant|actor)[ \t]+(\S+?)(?:@\{[^}]*\})?(?:[ \t]+as[ \t]+(.+))?$`)
	seqUse  = regexp.MustCompile(`^(?:activate|deactivate|destroy)[ \t]+(\S+)$`)
	// "A->>B: text", "A-->>+B: text", "A-xB", "A<<->>B".
	seqMsg = regexp.MustCompile(`^(\S+?)[ \t]*(?:<<)?(?:-->>|->>|-->|->|--x|-x|--\)|-\))(?:>>)?[ \t]*[+-]?[ \t]*([^\s:]+)[ \t]*(?::[ \t]*(.*))?$`)
)

func (b *builder) sequence(s string, pos int) {
	for pos < len(s) {
		end := lineEnd(s, pos)
		b.seqLine(s, pos, end)
		pos = end + 1
	}
}

func (b *builder) seqLine(s string, lo, hi int) {
	raw := s[lo:hi]
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "%%") {
		return
	}
	at := lo + strings.Index(raw, line)
	first, _, _ := strings.Cut(line, " ")
	if seqSkip[strings.ToLower(strings.TrimRight(first, ":"))] {
		return
	}
	if m := seqDecl.FindStringSubmatch(line); m != nil {
		label := ""
		if m[2] != "" {
			label, _ = unquote(m[2])
		}
		b.add(RoleParticipant, m[1], label, at+strings.Index(line, m[1]))
		return
	}
	if m := seqUse.FindStringSubmatch(line); m != nil {
		b.add(RoleParticipant, m[1], "", at+strings.Index(line, m[1]))
		return
	}
	m := seqMsg.FindStringSubmatchIndex(line)
	if m == nil {
		return
	}
	b.add(RoleParticipant, line[m[2]:m[3]], "", at+m[2])
	b.add(RoleParticipant, line[m[4]:m[5]], "", at+m[4])
	if m[6] >= 0 {
		text, d := unquote(line[m[6]:m[7]])
		b.edge(text, at+m[6]+d)
	}
}
