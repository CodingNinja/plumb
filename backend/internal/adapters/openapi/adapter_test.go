package openapi_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/config"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/openapi"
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

func extract(t *testing.T, path string, src []byte) contract.Output {
	t.Helper()
	out, err := openapi.Adapter{}.Extract(context.Background(), contract.Input{Path: repoPath(t, path), Bytes: src})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // testdata
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ops(out *contract.Output) []string {
	var got []string
	for i := range out.Entities {
		if e := &out.Entities[i]; e.Kind == contract.EntityAPIOp {
			got = append(got, e.Key+"|"+e.Name+"|"+e.Value)
		}
	}
	return got
}

func syms(out *contract.Output) []string {
	var got []string
	for i := range out.Symbols {
		s := &out.Symbols[i]
		got = append(got, string(s.Kind)+"|"+s.Name+"|"+s.QualifiedName)
	}
	return got
}

func check(t *testing.T, name string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s =\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()
	yamlSniff := contract.SniffOf([]byte("openapi: 3.0.3\ninfo:\n"))
	jsonSniff := contract.SniffOf(testdata(t, "petstore.json"))
	swaggerSniff := contract.SniffOf([]byte("swagger: \"2.0\"\n"))
	nested := contract.SniffOf([]byte("info:\n  openapi: 3\n"))
	for _, c := range []struct {
		path  string
		sniff contract.Sniff
		want  bool
	}{
		{"api/openapi.yaml", yamlSniff, true},
		{"api.yml", yamlSniff, true},
		{"api.json", jsonSniff, true},
		{"api.yaml", swaggerSniff, true},
		{"api.yaml", nested, false},
		{"api.yaml", nil, false},
		{"api.toml", yamlSniff, false},
		{"README.md", yamlSniff, false},
		{".env.example", yamlSniff, false},
	} {
		score, ok := openapi.Adapter{}.Match(repoPath(t, c.path), c.sniff)
		if ok != c.want || (ok && score != openapi.MatchScore) {
			t.Errorf("Match(%q) = %d, %v; want %v", c.path, score, ok, c.want)
		}
	}
	if openapi.MatchScore <= config.MatchScore {
		t.Error("openapi must outrank config")
	}
}

func TestJSONDocument(t *testing.T) {
	t.Parallel()
	out := extract(t, "api/petstore.json", testdata(t, "petstore.json"))
	check(t, "ops", ops(&out), []string{
		"listPets|listPets|GET /pets", "POST /pets|POST /pets|POST /pets", "deletePet|deletePet|DELETE /pets/{id}",
	})
	check(t, "symbols", syms(&out), []string{
		"endpoint|listPets|GET /pets", "endpoint|POST /pets|POST /pets", "endpoint|deletePet|DELETE /pets/{id}",
		"type|Pet|#/components/schemas/Pet", "type|Error|#/components/schemas/Error",
	})
	if out.Content.Title != "Pet store" || out.Content.TitleSource != doc.TitleFromAdapter {
		t.Errorf("title %q (%s)", out.Content.Title, out.Content.TitleSource)
	}
	if r := out.Symbols[0].Range; r.StartLine != 7 || r.EndLine != 7 {
		t.Errorf("listPets range %+v", r)
	}
}

func TestSwagger2(t *testing.T) {
	t.Parallel()
	out := extract(t, "legacy.yaml", testdata(t, "swagger2.yaml"))
	check(t, "ops", ops(&out), []string{"getThings|getThings|GET /things"})
	check(t, "symbols", syms(&out), []string{"endpoint|getThings|GET /things", "type|Thing|#/definitions/Thing"})
	if r := out.Symbols[0].Range; r.StartLine != 6 || r.EndLine != 7 {
		t.Errorf("range %+v", r)
	}
}

func TestNotOpenAPIFallsBackToConfig(t *testing.T) {
	t.Parallel()
	out := extract(t, "x.yaml", testdata(t, "notapi.yaml"))
	if len(ops(&out)) != 0 || len(out.Symbols) == 0 || out.Symbols[0].Kind != "config_key" {
		t.Errorf("symbols %v", syms(&out))
	}
}

func TestMalformed(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"openapi: [", "{\"openapi\": "} {
		if out := extract(t, "a.yaml", []byte(src)); len(out.Symbols) != 0 || len(out.Entities) != 0 {
			t.Errorf("%q: %v", src, syms(&out))
		}
	}
}

func TestTelltaleOpenAPI(t *testing.T) {
	t.Parallel()
	root := testsupport.Fixture(t, "small", "telltale")
	src, err := os.ReadFile(filepath.Join(root, "api", "openapi.yaml")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	score, ok := openapi.Adapter{}.Match(repoPath(t, "api/openapi.yaml"), contract.SniffOf(src))
	if !ok || score != openapi.MatchScore {
		t.Fatalf("Match = %d, %v", score, ok)
	}
	out := extract(t, "api/openapi.yaml", src)
	check(t, "ops", ops(&out), []string{
		"listTrips|listTrips|GET /trips", "createTrip|createTrip|POST /trips", "getTrip|getTrip|GET /trips/{id}", "exportTrip|exportTrip|GET /trips/{id}/export",
	})
}
