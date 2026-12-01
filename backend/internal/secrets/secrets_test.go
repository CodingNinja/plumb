package secrets_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/secrets"
)

// Test tokens are built by joining parts, so this file itself never holds a whole key-shaped string.
func j(parts ...string) string { return strings.Join(parts, "") }

var (
	awsKey    = j("AK", "IA", "IOSFODNN7EXAMPLE")
	ghp       = j("gh", "p_", "a1B2c3D4e5F6g7H8i9J0k1L2m3N4o5P6q7R8")
	gho       = j("gh", "o_", "Z9y8X7w6V5u4T3s2R1q0P9o8N7m6L5k4J3i2")
	ghPAT     = j("github", "_pat_", "11ABCDEFG0123456789_abcdefghijklmnopqrstuvwxyzAB")
	anthropic = j("sk-", "ant-", "api03-Xk29fPq8LmZt4RvW7yBn")
	openai    = j("sk-", "proj-", "Tq81ZxWv4LmN0pRs7YuKbC3d")
	slack     = j("xo", "xb-", "2840192837-48201938475-Gh7Kd9Qp")
	google    = j("AI", "za", "SyD8kQ2mN4pL6rT9vX1zB3cF5hJ7lW0yA2s")
	stripe    = j("sk", "_live_", "51HqZ8kL2mN4pQ6rS8tU0vW")
	jwt       = j("ey", "JhbGciOiJIUzI1NiJ9.", "ey", "JzdWIiOiIxMjM0NTY3ODkwIn0.", "dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk")
	pem       = j("-----BEGIN RSA ", "PRIVATE KEY-----\n", "MIIEpAIBAAKCAQEA3Tz2mr7SZiAMfQyuvBjM2nKx\n",
		"q8Vw4Lm9Pz0Rt7Ys2Bn5Kd1Fh3Jg6Wc8Xe0Ua4Qi\n", "-----END RSA ", "PRIVATE KEY-----")
)

func rules(text string) []string {
	var out []string
	for _, h := range secrets.Scan(text) {
		out = append(out, h.Rule)
	}
	return out
}

func TestScanFindsEachRule(t *testing.T) {
	cases := []struct{ rule, text, secret string }{
		{secrets.RuleAWSAccessKey, "AWS_KEY=" + awsKey, awsKey},
		{secrets.RuleGitHubToken, "token " + ghp + " here", ghp},
		{secrets.RuleGitHubToken, "export GH=" + gho, gho},
		{secrets.RuleGitHubToken, "use " + ghPAT, ghPAT},
		{secrets.RuleAnthropicKey, "ANTHROPIC_API_KEY=" + anthropic, anthropic},
		{secrets.RuleOpenAIKey, "OPENAI=" + openai, openai},
		{secrets.RuleSlackToken, "slack: " + slack, slack},
		{secrets.RuleGoogleAPIKey, "key=" + google, google},
		{secrets.RuleStripeKey, "STRIPE=" + stripe, stripe},
		{secrets.RuleJWT, "cookie " + jwt, jwt},
		{secrets.RulePrivateKey, "```\n" + pem + "\n```", pem},
		{secrets.RuleBearer, "Authorization: Bearer Zk4p9QmL2xR7tV1wY8nB", "Zk4p9QmL2xR7tV1wY8nB"},
		{secrets.RuleURLCredentials, "DATABASE_URL=postgres://harbor:Qx7vK2pLm9Rt@db.internal/harbor", "Qx7vK2pLm9Rt"},
		{secrets.RuleGeneric, `session_secret = "Hq7Zp2Lx9Vk4Tm8Rw3Ny"`, "Hq7Zp2Lx9Vk4Tm8Rw3Ny"},
		{secrets.RuleGeneric, "DB_PASSWORD: aB3dE5gH7jK9mN1pQ", "aB3dE5gH7jK9mN1pQ"},
	}
	for _, c := range cases {
		hs := secrets.Scan(c.text)
		if len(hs) != 1 || hs[0].Rule != c.rule || c.text[hs[0].Start:hs[0].End] != c.secret {
			t.Errorf("%s: Scan(%q) = %+v", c.rule, c.text, hs)
		}
		if m := secrets.Mask(c.text); strings.Contains(m, c.secret) || !strings.Contains(m, "⟦REDACTED:"+c.rule+"#1⟧") {
			t.Errorf("%s: Mask = %q", c.rule, m)
		}
	}
}

func TestScanLeavesOrdinaryTextAlone(t *testing.T) {
	for _, text := range []string{
		"Choose a strong password and keep your API key in the keychain.",
		"The password: is set during onboarding, and the token is refreshed hourly.",
		"Password: see the team vault",
		"SESSION_SECRET=\nDATABASE_URL=\n",
		"password = changeme_changeme_123",
		"api_key: ${API_KEY_FROM_ENVIRONMENT}",
		"token = <your-token-goes-here>",
		"secret_file: /etc/plumb/Prod2024/secret.txt",
		"auth_token_count = 12345678901234567890",
		"the_password_policy = minimum-length-sixteen-chars",
		"connect to postgres://user:password@localhost/app",
		"https://user:${PASSWORD}@example.com",
		"Authorization: Bearer <token>",
		"Bearer tokens are sent in the Authorization header.",
		"-----BEGIN RSA PRIVATE KEY-----\n...\n-----END RSA PRIVATE KEY-----",
		"Files start with -----BEGIN OPENSSH PRIVATE KEY----- and you must never commit them.",
		"Install scikit-learn and sk-video; ask the risk-assessment team.",
		"AKIA is the prefix of AWS access keys; ghp_ starts a GitHub token.",
		"git commit 4f2a9c1e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39",
	} {
		if got := rules(text); len(got) != 0 {
			t.Errorf("Scan(%q) = %v, want nothing", text, got)
		}
	}
}

func TestPlaceholdersAreStablePerDocument(t *testing.T) {
	other := j("AK", "IA", "Z7Y6X5W4V3U2T1S0")
	doc := "a=" + awsKey + "\nb=" + other + "\nagain " + awsKey + "\n" + ghp + "\n"
	want := "a=⟦REDACTED:aws_access_key#1⟧\nb=⟦REDACTED:aws_access_key#2⟧\nagain ⟦REDACTED:aws_access_key#1⟧\n" +
		"⟦REDACTED:github_token#1⟧\n"
	if got := secrets.Mask(doc); got != want {
		t.Errorf("Mask:\n got %q\nwant %q", got, want)
	}
	if secrets.Mask(doc) != secrets.Mask(doc) {
		t.Error("Mask is not deterministic")
	}
	// A range that cuts through a secret still replaces the whole secret, never a fragment of it.
	r := secrets.Redact(doc)
	if got := r.Text(5, 12); got != "⟦REDACTED:aws_access_key#1⟧" {
		t.Errorf("Text(5,12) = %q", got)
	}
	if got := secrets.Partial(awsKey); got != "AKIA************MPLE" {
		t.Errorf("Partial = %q", got)
	}
	if got := secrets.Partial("short-secret"); got != "************" {
		t.Errorf("Partial(short) = %q", got)
	}
}

func TestNeverRead(t *testing.T) {
	for p, want := range map[string]bool{
		".env": true, "app/.env.local": true, ".env.example": false, "certs/server.pem": true, "a.p12": true,
		"deploy.key": true, "id_rsa.pub": true, "credentials-prod.json": true, "release.keystore": true,
		"docs/keys.md": false, "README.md": false,
	} {
		if got := secrets.NeverRead(p); got != want {
			t.Errorf("NeverRead(%q) = %v, want %v", p, got, want)
		}
	}
}
