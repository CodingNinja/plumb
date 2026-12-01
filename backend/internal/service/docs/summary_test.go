package docs

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSummaryOf(t *testing.T) {
	if got := SummaryOf("  Engine   control\nflow. "); got != "Engine control flow." {
		t.Fatalf("collapse: %q", got)
	}
	if got := SummaryOf(""); got != "" {
		t.Fatalf("empty: %q", got)
	}
	long := strings.Repeat("word ", 100)
	got := SummaryOf(long)
	if n := utf8.RuneCountInString(got); n > SummaryMax || !strings.HasSuffix(got, "…") || strings.Contains(got, " …") {
		t.Fatalf("long: %d %q", n, got)
	}
}
