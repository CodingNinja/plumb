package config_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/config"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/testsupport"
)

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func extractBytes(t *testing.T, path string, src []byte) contract.Output {
	t.Helper()
	out, err := config.Adapter{}.Extract(context.Background(), contract.Input{Path: repoPath(t, path), Bytes: src})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func extractFile(t *testing.T, path, file string) (contract.Output, []byte) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", file)) //nolint:gosec // testdata
	if err != nil {
		t.Fatal(err)
	}
	return extractBytes(t, path, src), src
}

type key struct {
	path       string
	start, end int
}

func keys(out *contract.Output) []key {
	var ks []key
	for i := range out.Symbols {
		s := &out.Symbols[i]
		if s.Kind != "config_key" {
			continue
		}
		ks = append(ks, key{s.QualifiedName, s.Range.StartLine, s.Range.EndLine})
	}
	return ks
}

func assertKeys(t *testing.T, out *contract.Output, want []key) {
	t.Helper()
	got := keys(out)
	if len(got) != len(want) {
		t.Fatalf("keys = %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		"a.yaml": true, "deploy/b.yml": true, "c.json": true, "d.toml": true, ".env.example": true, "app/.env.example": true,
		"E.YAML": true,
		".env":   false, ".env.local": false, ".env.production": false, ".env.example.bak": false, "x.env": false,
		"README.md": false, "main.go": false, "Makefile": false,
	} {
		score, ok := config.Adapter{}.Match(repoPath(t, p), nil)
		if ok != want || (ok && score != config.MatchScore) {
			t.Errorf("Match(%q) = %d, %v; want %v", p, score, ok, want)
		}
	}
}

func TestYAMLKeys(t *testing.T) {
	t.Parallel()
	out, _ := extractFile(t, "conf/sample.yaml", "sample.yaml")
	assertKeys(t, &out, []key{
		{"server", 2, 8},
		{"server.host", 3, 3},
		{"server.port", 4, 4},
		{"server.tls", 5, 8},
		{"server.tls.cert", 6, 6},
		{"server.tls.deep", 7, 8},
		{"db", 9, 14},
		{"db.password", 10, 10},
		{"db.url", 11, 11},
		{"db.note", 12, 14},
		{"list", 15, 15},
		{"base", 16, 17},
		{"base.retries", 17, 17},
		{"other", 18, 20},
		{"other.extra", 20, 20},
	})
}

func TestYAMLEntitiesAndValues(t *testing.T) {
	t.Parallel()
	out, _ := extractFile(t, "conf/sample.yaml", "sample.yaml")
	vals := map[string]string{}
	for _, e := range out.Entities {
		if e.Kind != contract.EntityConfigKey || e.RuleID != config.RuleKey || e.Basis != doc.BasisObserved {
			t.Errorf("entity %+v", e)
		}
		vals[e.Key] = e.Value
	}
	for k, want := range map[string]string{"server.port": "8080", "db.url": "postgres://x", "db.note": "multi\nline", "server": "", "list": "", "db.password": ""} {
		if got, ok := vals[k]; !ok || got != want {
			t.Errorf("value of %q = %q (present %v), want %q", k, got, ok, want)
		}
	}
	if len(out.Entities) != len(out.Symbols) {
		t.Errorf("%d entities, %d symbols", len(out.Entities), len(out.Symbols))
	}
}

func TestYAMLTopLevelKeyOnTheKeyLine(t *testing.T) {
	t.Parallel()
	src := "trim:\n  rate_hz: 20\n"
	out := extractBytes(t, "c.yaml", []byte(src))
	s := out.Symbols[1]
	if s.QualifiedName != "trim.rate_hz" || src[s.Range.StartByte:s.Range.EndByte] != "rate_hz: 20" || s.Range.Col != 3 {
		t.Errorf("symbol = %+v", s)
	}
}

func TestJSONKeys(t *testing.T) {
	t.Parallel()
	out, _ := extractFile(t, "c/sample.json", "sample.json")
	assertKeys(t, &out, []key{
		{"name", 2, 2},
		{"server", 3, 3},
		{"server.port", 3, 3},
		{"server.tls", 3, 3},
		{"server.tls.cert", 3, 3},
		{"server.tls.deep", 3, 3},
		{"tags", 4, 4},
		{"empty", 5, 5},
		{"ünï", 6, 6},
	})
	s := out.Symbols[4]
	if s.Range.Col != 34 {
		t.Errorf("col of %s = %d", s.QualifiedName, s.Range.Col)
	}
}

func TestTOMLKeys(t *testing.T) {
	t.Parallel()
	out, _ := extractFile(t, "Cargo2.toml", "sample.toml")
	assertKeys(t, &out, []key{
		{"title", 1, 1},
		{"server", 3, 10},
		{"server.port", 4, 4},
		{"server.tls", 6, 10},
		{"server.tls.cert", 7, 7},
		{"server.tls.deep", 9, 10},
		{"items", 12, 13},
	})
}

func TestEnvExampleKeysOnly(t *testing.T) {
	t.Parallel()
	out, src := extractFile(t, "app/.env.example", "env.example")
	assertKeys(t, &out, []key{{"DATABASE_URL", 2, 2}, {"API_PORT", 3, 3}, {"SPACED", 4, 4}})
	for _, e := range out.Entities {
		if e.Value != "" {
			t.Errorf("entity %s carries value %q", e.Key, e.Value)
		}
	}
	for _, s := range out.Symbols {
		if strings.Contains(s.Signature, "postgres") || strings.Contains(s.Signature, "3000") {
			t.Errorf("symbol leaks a value: %+v", s)
		}
	}
	if len(src) == 0 {
		t.Fatal("empty testdata")
	}
}

func TestMalformedAndNonMapping(t *testing.T) {
	t.Parallel()
	bad, _ := extractFile(t, "bad.yaml", "bad.yaml")
	if len(bad.Symbols) != 0 || bad.Content.ParseStatus != doc.ParseComplete || bad.Content.LineCount == 0 {
		t.Errorf("malformed yaml: %d symbols, status %q", len(bad.Symbols), bad.Content.ParseStatus)
	}
	for path, src := range map[string]string{
		"a.json": `{"a": [1,`, "b.json": `[1, 2]`, "c.json": ``, "d.toml": "a = \n", "e.yaml": "- 1\n- 2\n", "f.yaml": "", "g.json": `{"a":1,}`,
	} {
		if out := extractBytes(t, path, []byte(src)); len(out.Symbols) != 0 {
			t.Errorf("%s: %d symbols", path, len(out.Symbols))
		}
	}
}

func TestDuplicateKeysKeepFirst(t *testing.T) {
	t.Parallel()
	if out := extractBytes(t, "a.json", []byte(`{"a": 1, "a": 2}`)); len(out.Symbols) != 1 || out.Entities[0].Value != "1" {
		t.Errorf("json: %+v", out.Entities)
	}
}

func TestCRLFAndBOMRanges(t *testing.T) {
	t.Parallel()
	src := "\xef\xbb\xbfa:\r\n  b: 1\r\n"
	out := extractBytes(t, "x.yaml", []byte(src))
	if len(out.Symbols) != 2 {
		t.Fatalf("symbols %d", len(out.Symbols))
	}
	r := out.Symbols[1].Range
	if got := src[r.StartByte:r.EndByte]; got != "b: 1" || r.StartLine != 2 {
		t.Errorf("range %+v -> %q", r, got)
	}
}

func TestDeterministic(t *testing.T) {
	t.Parallel()
	a, _ := extractFile(t, "x.yaml", "sample.yaml")
	b, _ := extractFile(t, "x.yaml", "sample.yaml")
	if len(a.Symbols) != len(b.Symbols) {
		t.Fatal("not deterministic")
	}
	for i := range a.Symbols {
		if a.Symbols[i] != b.Symbols[i] {
			t.Errorf("symbol %d differs", i)
		}
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (config.Adapter{}).Extract(ctx, contract.Input{Path: repoPath(t, "a.yaml"), Bytes: []byte("a: 1\n")}); err == nil {
		t.Error("cancelled context not reported")
	}
}

func TestTelltaleFixture(t *testing.T) {
	t.Parallel()
	root := testsupport.Fixture(t, "small", "telltale")
	src, err := os.ReadFile(filepath.Join(root, "config", "telltale.yaml")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	out := extractBytes(t, "config/telltale.yaml", src)
	var got []string
	for _, e := range out.Entities {
		got = append(got, e.Key+"="+e.Value)
	}
	want := "trim=,trim.rate_hz=20,trim.max_angle=12,ble=,ble.scan_timeout_ms=5000,dashboard=,dashboard.refresh_s=5"
	if strings.Join(got, ",") != want {
		t.Errorf("entities = %v", got)
	}
}
