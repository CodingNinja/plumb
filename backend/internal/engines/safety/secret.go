package safety

import (
	"encoding/json/v2"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/secrets"
)

// RuleSecretInDoc is the rule id of a password or key written in a document (APP_DESIGN §13.4).
var RuleSecretInDoc = engine.MustRuleID("safety.secret_in_doc@1")

// KindSecret is the evidence detail kind of a secret finding.
const KindSecret = "secret"

const (
	secretTitle   = "{doc_name} has a password or key written in it"
	secretSummary = "A password or key is written in this document. Anyone who can read the repository can read it.\n" +
		"`{doc_path}` has {what} on line {line}. Plumb keeps only a masked copy of it, never the value itself.\n" +
		"Take it out of the document, then ask whoever issued it for a new one: the old one stays in the project's " +
		"history. This card closes by itself once the document no longer has it."
	secretFix = "{doc_path} line {line} contains {what}, masked here as {placeholder}: {excerpt}\n" +
		"Remove the value from the document and point readers to where it is kept instead (an environment " +
		"variable or the team's password manager). Never print, copy or guess the value. Tell the user the value " +
		"must be replaced with a new one, because it remains in the project's history. When done, the finding will " +
		"close automatically."
)

// what says in plain words what each scanner rule found.
var what = map[string]string{
	secrets.RuleAWSAccessKey:   "an Amazon Web Services access key",
	secrets.RuleGitHubToken:    "a GitHub access token",
	secrets.RuleAnthropicKey:   "an Anthropic API key",
	secrets.RuleOpenAIKey:      "an OpenAI API key",
	secrets.RuleSlackToken:     "a Slack access token",
	secrets.RuleGoogleAPIKey:   "a Google API key",
	secrets.RuleStripeKey:      "a Stripe secret key",
	secrets.RulePrivateKey:     "a private key",
	secrets.RuleJWT:            "a sign-in token",
	secrets.RuleBearer:         "an access token",
	secrets.RuleURLCredentials: "a password inside a web address",
	secrets.RuleGeneric:        "a password or secret value",
}

// SecretDetail is the evidence.detail of a secret finding. It never holds the secret: Masked shows at most its
// first and last four characters (secrets.Partial).
type SecretDetail struct {
	Kind        string `json:"kind"`
	SecretRule  string `json:"secret_rule"`
	Placeholder string `json:"placeholder"`
	Masked      string `json:"masked"`
	Length      int    `json:"length"`
	// Count is how many times the same value appears in the document.
	Count int `json:"count"`
}

func secretRule() engine.Rule {
	return engine.Rule{
		ID: RuleSecretInDoc, Label: "Password or key in a document",
		Description: "A document contains a password, access key or private key that anyone who can read the project can copy.",
		Pack:        engine.PackCore, Category: engine.CategorySafety, DefaultSeverity: engine.High, Basis: engine.Observed,
		TitleTemplate: secretTitle, SummaryTemplate: secretSummary, FixPromptTemplate: secretFix,
	}
}

// secretFindings returns one candidate per distinct secret value of the document, in order of first appearance;
// the evidence key is the placeholder's rule#n, stable per document.
func secretFindings(d *Doc, text string, red *secrets.Redaction) ([]engine.Candidate, error) {
	type group struct {
		first int
		count int
	}
	groups := map[string]*group{}
	var order []string
	for i, ph := range red.Placeholders {
		if g := groups[ph]; g != nil {
			g.count++
			continue
		}
		groups[ph] = &group{first: i, count: 1}
		order = append(order, ph)
	}
	out := make([]engine.Candidate, 0, len(order))
	for _, ph := range order {
		g := groups[ph]
		h := red.Hits[g.first]
		line := 1 + strings.Count(text[:h.Start], "\n")
		from := strings.LastIndexByte(text[:h.Start], '\n') + 1
		to := len(text)
		if k := strings.IndexByte(text[h.End:], '\n'); k >= 0 {
			to = h.End + k
		}
		ex := excerpt(red.Text(from, to))
		detail, err := json.Marshal(SecretDetail{
			Kind: KindSecret, SecretRule: h.Rule, Placeholder: ph, Masked: secrets.Partial(text[h.Start:h.End]),
			Length: h.End - h.Start, Count: g.count,
		})
		if err != nil {
			return nil, err
		}
		v := map[string]string{
			"doc_path": d.Path, "doc_name": engine.DocName(d.Path), "what": what[h.Rule], "line": strconv.Itoa(line),
			"placeholder": ph, "excerpt": ex,
		}
		t, err := engine.RenderTemplate(secretTitle, v)
		if err != nil {
			return nil, err
		}
		sum, err := engine.RenderTemplate(secretSummary, v)
		if err != nil {
			return nil, err
		}
		f, err := engine.RenderTemplate(secretFix, v)
		if err != nil {
			return nil, err
		}
		out = append(out, engine.Candidate{
			Rule:       RuleSecretInDoc,
			Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Path, Line: line},
			SubjectKey: d.UID, EvidenceKey: strings.TrimSuffix(strings.TrimPrefix(ph, "⟦REDACTED:"), "⟧"),
			Evidence: []engine.Evidence{{
				Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, StartLine: line, EndLine: line,
				Excerpt: ex, Detail: detail,
			}},
			Severity: engine.High, Basis: engine.Observed, Title: t, Explanation: engine.Explanation{Summary: sum},
			FixPrompt: f,
		})
	}
	return out, nil
}
