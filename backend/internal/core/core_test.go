package core

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func mustPath(t *testing.T, s string) RepoPath {
	t.Helper()
	p, err := ParseRepoPath(s)
	if err != nil {
		t.Fatalf("ParseRepoPath(%q): %v", s, err)
	}
	return p
}

func TestParseRepoPath(t *testing.T) {
	valid := []string{"a", "docs/a.md", "docs/sub dir/ü.md", `odd\name.md`, "a..b/c", ".github/x.yml"}
	for _, s := range valid {
		p := mustPath(t, s)
		if p.String() != s {
			t.Errorf("ParseRepoPath(%q).String() = %q", s, p.String())
		}
	}
	invalid := []string{"", ".", "/abs", "a/", "a//b", "./a", "a/./b", "..", "../a", "a/../b", "a/..", "a\x00b"}
	for _, s := range invalid {
		if _, err := ParseRepoPath(s); !errors.Is(err, ErrInvalidRepoPath) {
			t.Errorf("ParseRepoPath(%q) error = %v, want ErrInvalidRepoPath", s, err)
		}
	}
}

func TestRepoPathValueSemantics(t *testing.T) {
	a := mustPath(t, "docs/a.md")
	b := mustPath(t, strings.Join([]string{"docs", "a.md"}, "/"))
	if a != b {
		t.Fatal("equal paths parsed separately must compare equal")
	}
	if a.Base() != "a.md" || a.Ext() != ".md" {
		t.Errorf("Base, Ext = %q, %q", a.Base(), a.Ext())
	}
	var zero RepoPath
	if !zero.IsZero() || zero.String() != "" || a.IsZero() {
		t.Error("zero value must be empty and only the zero value IsZero")
	}
	paths := []RepoPath{mustPath(t, "b"), mustPath(t, "a/z"), zero, mustPath(t, "a")}
	slices.SortFunc(paths, RepoPath.Compare)
	got := make([]string, 0, len(paths))
	for _, p := range paths {
		got = append(got, p.String())
	}
	if want := []string{"", "a", "a/z", "b"}; !slices.Equal(got, want) {
		t.Errorf("sorted = %q, want %q", got, want)
	}
}

func TestParseContentOID(t *testing.T) {
	sha1 := strings.Repeat("0123456789abcdef", 3)[:40]
	sha256 := strings.Repeat("0123456789abcdef", 4)
	for s, algo := range map[string]HashAlgo{sha1: HashSHA1, sha256: HashSHA256} {
		o, err := ParseContentOID(s)
		if err != nil {
			t.Fatalf("ParseContentOID(%q): %v", s, err)
		}
		if o.String() != s || o.Algo() != algo {
			t.Errorf("ParseContentOID(%q) = %q, algo %d", s, o.String(), o.Algo())
		}
	}
	invalid := []string{"", "abc123", strings.ToUpper(sha1), sha1[:39] + "g", sha1 + "0", sha256[:63]}
	for _, s := range invalid {
		if _, err := ParseContentOID(s); !errors.Is(err, ErrInvalidContentOID) {
			t.Errorf("ParseContentOID(%q) error = %v, want ErrInvalidContentOID", s, err)
		}
	}
	var zero ContentOID
	if !zero.IsZero() || zero.Algo() != 0 || zero.Compare(ContentOID{}) != 0 {
		t.Error("zero value must be empty with no algo")
	}
}

// The expected ids were computed outside Go with Python's hashlib and base64.b32encode (lowercased, unpadded,
// first 20 characters), the same recipe as the Swift PlumbCore.DocUID.
func TestDocUIDMatchesTheSharedRecipe(t *testing.T) {
	path := mustPath(t, "docs/a.md")
	firstSeen := time.Date(2025, 11, 13, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		got  DocUID
		want string
		kind DocUIDKind
	}{
		{CommittedDocUID("abc123", path), "d_bktsg4xelvutsdyr6u2p", DocCommitted},
		{BranchOnlyDocUID("repo1", path, "0123456789abcdef0123456789abcdef01234567"), "b_szgjawhqmkuhaumxmeqn", DocBranchOnly},
		{ProvisionalDocUID("repo1", path, firstSeen), "p_qwdmztfmygz3u7b7kh6r", DocProvisional},
	}
	for _, c := range cases {
		if c.got.String() != c.want || c.got.Kind() != c.kind {
			t.Errorf("got %q kind %d, want %q kind %d", c.got, c.got.Kind(), c.want, c.kind)
		}
		parsed, err := ParseDocUID(c.want)
		if err != nil || parsed != c.got {
			t.Errorf("ParseDocUID(%q) = %q, %v", c.want, parsed, err)
		}
	}
	if CommittedDocUID("abc123", path) == CommittedDocUID("abc123", mustPath(t, "docs/b.md")) {
		t.Error("different origin paths must give different ids")
	}
}

func TestParseDocUIDRejects(t *testing.T) {
	invalid := []string{"", "d_", "x_bktsg4xelvutsdyr6u2p", "d_bktsg4xelvutsdyr6u2", "d_bktsg4xelvutsdyr6u2pq", "d_BKTSG4XELVUTSDYR6U2P", "d_bktsg4xelvutsdyr6u21"}
	for _, s := range invalid {
		if _, err := ParseDocUID(s); !errors.Is(err, ErrInvalidDocUID) {
			t.Errorf("ParseDocUID(%q) error = %v, want ErrInvalidDocUID", s, err)
		}
	}
}

type record struct {
	Doc     DocUID     `json:"doc"`
	Path    RepoPath   `json:"path"`
	Content ContentOID `json:"content"`
}

func TestJSONRoundTrip(t *testing.T) {
	oid, err := ParseContentOID(strings.Repeat("ab", 20))
	if err != nil {
		t.Fatal(err)
	}
	in := record{Doc: CommittedDocUID("abc123", mustPath(t, "docs/a.md")), Path: mustPath(t, "docs/a.md"), Content: oid}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"doc":"d_bktsg4xelvutsdyr6u2p","path":"docs/a.md","content":"` + strings.Repeat("ab", 20) + `"}`
	if string(data) != want {
		t.Errorf("Marshal = %s, want %s", data, want)
	}
	var out record
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round trip = %+v, want %+v", out, in)
	}
	var zero record
	if err := json.Unmarshal([]byte(`{"doc":"","path":"","content":""}`), &zero); err != nil || zero != (record{}) {
		t.Errorf("empty strings must decode to zero values: %+v, %v", zero, err)
	}
	for _, bad := range []string{`{"doc":"d_x"}`, `{"path":"../a"}`, `{"content":"abc"}`} {
		if err := json.Unmarshal([]byte(bad), &out); err == nil {
			t.Errorf("Unmarshal(%s) succeeded, want a validation error", bad)
		}
	}
}
