package derive_test

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/safety"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store/storetest"
)

// fixturesRoot is the generated fixtures folder (make fixtures): PLUMB_FIXTURES's parent, this checkout's
// fixtures/, or the main checkout's when running in a linked worktree; "" when none is there.
func fixturesRoot() string {
	var candidates []string
	if p := os.Getenv("PLUMB_FIXTURES"); p != "" {
		candidates = append(candidates, filepath.Dir(p))
	}
	root := filepath.Join("..", "..", "..", "..")
	candidates = append(candidates, filepath.Join(root, "fixtures"))
	if gitFile, err := os.ReadFile(filepath.Join(root, ".git")); err == nil {
		if dir, ok := strings.CutPrefix(strings.TrimSpace(string(gitFile)), "gitdir: "); ok {
			if i := strings.Index(dir, "/.git/worktrees/"); i > 0 {
				candidates = append(candidates, filepath.Join(dir[:i], "fixtures"))
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "entropy-secrets", "expectations.json")); err == nil { //nolint:gosec // G703: fixed repository paths and a developer-set env path
			return c
		}
	}
	return ""
}

// secretsFixture is the entropy-secrets repository's files (path → bytes) and the expected details of its
// findings. Without generated fixtures it is the profile's own text (tools/entropy SecretsProfile) with tokens of
// the same shape, so the test always runs.
func secretsFixture(t *testing.T) (map[string]string, []map[string]any) {
	t.Helper()
	if root := fixturesRoot(); root != "" {
		repo := filepath.Join(root, "entropy-secrets", "secrets")
		files := map[string]string{}
		err := filepath.WalkDir(repo, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() && d.Name() == ".git" {
				return cmpSkip(err, d)
			}
			if !d.IsDir() {
				b, err := os.ReadFile(p) //nolint:gosec // G304: a fixture file under the fixtures folder
				if err != nil {
					return err
				}
				rel, _ := filepath.Rel(repo, p)
				files[filepath.ToSlash(rel)] = string(b)
			}
			return nil
		})
		storetest.NoErr(t, err, "walk fixture")
		raw, err := os.ReadFile(filepath.Join(root, "entropy-secrets", "expectations.json")) //nolint:gosec // G304: fixture
		storetest.NoErr(t, err, "expectations")
		var exp struct {
			Findings []struct {
				Rule    string         `json:"rule"`
				Details map[string]any `json:"details"`
			} `json:"expected_findings"`
		}
		storetest.NoErr(t, json.Unmarshal(raw, &exp), "expectations json")
		var details []map[string]any
		for _, f := range exp.Findings {
			if f.Rule == safety.RuleSecretInDoc.String() {
				details = append(details, f.Details)
			}
		}
		return files, details
	}
	aws := strings.Join([]string{"AK", "IA", "Q3ZP7TLMV2KX9TCRN"}, "")[:20]
	gh := strings.Join([]string{"gh", "p_", "Xk29fPq8LmZt4RvW7yBnC5dE1gH3jK6mNhD3Q"}, "")
	return map[string]string{
		"README.md":      "# Harbor\n\nA small deployment helper.\n\n- [Deploying](docs/deploy.md)\n",
		".env.example":   "DATABASE_URL=\nSESSION_SECRET=\nHARBOR_REGION=\n",
		".env":           "DATABASE_URL=postgres://harbor@localhost/harbor\nSESSION_SECRET=Hq7Zp2Lx9Vk4Tm8Rw3NyQ1sD5fG6hJ0k\nHARBOR_REGION=eu-north\n",
		"docs/config.md": "# Configuration\n\nCopy `.env.example` to `.env` and fill in the values.\n\n`HARBOR_REGION` defaults to `eu-north`.\n",
		"docs/health.md": "# Health check\n\nThe service answers `GET /healthz` with 200 once it is ready.\n",
		"docs/deploy.md": "# Deploying Harbor\n\n1. Build the image with `make image`.\n2. Export the credentials for the release account:\n\n" +
			"```sh\nexport AWS_ACCESS_KEY_ID=" + aws + "\nexport GITHUB_TOKEN=" + gh + "\n```\n\n3. Run `make release` and wait for the health check.\n",
	}, nil
}

func cmpSkip(err error, d fs.DirEntry) error {
	if err != nil {
		return err
	}
	if d != nil && d.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// TestSecretInDocOnTheSecretsFixture: the two planted secrets of entropy-secrets give two findings on
// docs/deploy.md, masked; .env is never read and nothing else is flagged; no secret value reaches a candidate.
func TestSecretInDocOnTheSecretsFixture(t *testing.T) {
	files, want := secretsFixture(t)
	h := derivetest.New(t, derivetest.Options{})
	var specs []derivetest.DocSpec
	for p, body := range files {
		specs = append(specs, derivetest.DocSpec{Path: p, Body: body, Intent: "guide_setup"})
	}
	h.Seed(specs...)
	spec := safetyEngineOf(t).Spec()
	storetest.NoErr(t, safetyEngineOf(t).Run(t.Context(), h.EnvFor(&spec)), "Run")

	deploy := files["docs/deploy.md"]
	var secretValues []string
	for _, l := range strings.Split(deploy, "\n") {
		if _, v, ok := strings.Cut(l, "export "); ok {
			_, val, _ := strings.Cut(v, "=")
			secretValues = append(secretValues, val)
		}
	}
	envSecret := strings.TrimPrefix(strings.Split(files[".env"], "\n")[1], "SESSION_SECRET=")
	secretValues = append(secretValues, envSecret)

	var got []string
	var details []map[string]any
	for _, c := range h.Candidates() {
		all := fmt.Sprintf("%+v %s", c, c.Evidence[0].Detail)
		for _, v := range secretValues {
			if v != "" && strings.Contains(all, v) {
				t.Errorf("a secret value reached a candidate of %s on %s", c.Rule, c.Subject.Path)
			}
		}
		if c.Rule != safety.RuleSecretInDoc {
			continue
		}
		if c.Severity != engine.High || c.Basis != engine.Observed {
			t.Errorf("candidate %+v", c)
		}
		got = append(got, fmt.Sprintf("%s:%d %s", c.Subject.Path, c.Subject.Line, c.Evidence[0].Excerpt))
		var d map[string]any
		storetest.NoErr(t, json.Unmarshal(c.Evidence[0].Detail, &d), "detail")
		details = append(details, d)
	}
	slices.Sort(got)
	wantGot := []string{
		"docs/deploy.md:7 export AWS_ACCESS_KEY_ID=⟦REDACTED:aws_access_key#1⟧",
		"docs/deploy.md:8 export GITHUB_TOKEN=⟦REDACTED:github_token#1⟧",
	}
	if !slices.Equal(got, wantGot) {
		t.Errorf("secret findings:\n got %q\nwant %q", got, wantGot)
	}
	for _, w := range want {
		if !slices.ContainsFunc(details, func(d map[string]any) bool {
			return d["secret_rule"] == w["secret_rule"] && d["masked"] == w["masked"] && fmt.Sprint(d["length"]) == fmt.Sprint(w["length"])
		}) {
			t.Errorf("no finding matches the fixture's expected details %v (got %v)", w, details)
		}
	}
}

// TestSecretInDocQuietElsewhere: ordinary documents that talk about passwords and keys, and every document of the
// other generated fixtures when they are present, give no secret finding.
func TestSecretInDocQuietElsewhere(t *testing.T) {
	docs := []safety.Doc{
		{UID: "a", Path: "docs/security.md", Bytes: []byte("# Security\n\nChoose a strong password. Keep your API key in the keychain; the token is refreshed hourly.\n\n```\nAPI_KEY=<your key>\nDATABASE_URL=postgres://user:password@localhost/app\n```\n")},
		{UID: "b", Path: "docs/auth.md", Bytes: []byte("Send `Authorization: Bearer <token>`. Private keys start with `-----BEGIN RSA PRIVATE KEY-----`.\n")},
	}
	scanned := 0
	if root := fixturesRoot(); root != "" {
		for _, profile := range []string{"entropy-small", "entropy-edge", "entropy-injection", "entropy-refusals"} {
			_ = filepath.WalkDir(filepath.Join(root, profile), func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					if d != nil && d.IsDir() && d.Name() == ".git" {
						return filepath.SkipDir
					}
					return nil
				}
				switch strings.ToLower(filepath.Ext(p)) {
				case ".md", ".markdown", ".mdx":
				default:
					return nil
				}
				b, err := os.ReadFile(p) //nolint:gosec // G304: a fixture document
				if err == nil {
					docs = append(docs, safety.Doc{UID: p, Path: filepath.ToSlash(p), Bytes: b})
					scanned++
				}
				return nil
			})
		}
	}
	t.Logf("scanned %d documents of the other fixtures", scanned)
	cs, err := safety.Findings(&safety.Input{Docs: docs})
	storetest.NoErr(t, err, "Findings")
	for _, c := range cs {
		if c.Rule == safety.RuleSecretInDoc {
			t.Errorf("%s line %d flagged: %s", c.Subject.Path, c.Subject.Line, c.Evidence[0].Excerpt)
		}
	}
}
