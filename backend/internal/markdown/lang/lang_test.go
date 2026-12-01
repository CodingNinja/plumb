package lang_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/lang"
	"plumb.app/backend/internal/testsupport/fixtree"
)

func TestDetectProse(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"english", "The service is running and the logs are written to the disk, which should be enough for now.", "en"},
		{"german", "Der Dienst läuft rund um die Uhr. Es sollte eigentlich nichts schiefgehen.", "de"},
		{"french", "Le service est disponible et les journaux sont écrits dans le fichier de configuration.", "fr"},
		{"spanish", "El servicio está disponible y los registros se escriben en el archivo de configuración.", "es"},
		{"italian", "Il servizio è disponibile e i registri sono scritti nel file di configurazione che non cambia.", "it"},
		{"dutch", "De dienst is niet beschikbaar en het logboek wordt naar een bestand geschreven met een naam.", "nl"},
		{"portuguese", "O serviço está disponível e os registros são gravados no arquivo de configuração não editável.", "pt"},
		{"japanese", "まず道具をインストールします。たぶん数分で終わります。", "ja"},
		{"japanese mostly kanji", "設定を読んでください。ありがとう。", "ja"},
		{"korean", "서비스는 하루 종일 실행됩니다. 아무 문제 없어야 합니다.", "ko"},
		{"chinese", "服务全天运行。应该不会出现任何问题。", "zh"},
		{"russian", "Сервис работает круглосуточно. Ничего не должно сломаться.", "ru"},
		{"ukrainian", "Сервіс працює цілодобово. Нічого не повинно зламатися, їх немає.", "uk"},
		{"too short", "Hello there", lang.Unknown},
		{"empty", "", lang.Unknown},
		{"only numbers", "1234 5678 90 12 34 56 78", lang.Unknown},
		{"no stop words", "Plumb Gradle Kubernetes Terraform Prometheus Grafana Loki Tempo", lang.Unknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := lang.Detect(c.text); got != c.want {
				t.Errorf("Detect(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}

func TestDetectMarkdownStripsCodeAndURLs(t *testing.T) {
	german := "# Titel\n\nDer Dienst läuft rund um die Uhr.\n\n"
	// English-looking code and links around German prose must not tip it.
	src := german + "```sh\nthe quick brown fox is not the one that will be used for all of this\n```\n\n" +
		"    the and is are of to in that it for with as this on be by\n\n" +
		"`the and is are of to in that it` und [Link](https://example.com/the/and/is/are/of/to/in/that.html) " +
		"https://example.com/the-and-is-are-of-to-in-that-it-for-with-as-this\n"
	if got := lang.DetectMarkdown(src); got != "de" {
		t.Errorf("DetectMarkdown = %q, want de", got)
	}
	if got := lang.DetectMarkdown("```\nDer Dienst läuft rund um die Uhr es sollte nichts\n```\n"); got != lang.Unknown {
		t.Errorf("only code = %q, want unknown", got)
	}
}

func TestDetectBlocksSkipsCodeSpans(t *testing.T) {
	text := "Der Dienst läuft the and is are of to in that it for with as rund um die Uhr."
	codeStart := strings.Index(text, "the and")
	codeEnd := strings.Index(text, " rund")
	blocks := []doc.TextBlock{{
		Kind: doc.TextParagraph,
		Text: text,
		Spans: []doc.TextSpan{
			{TextStart: 0, TextEnd: codeStart, Kind: doc.SpanText},
			{TextStart: codeStart, TextEnd: codeEnd, Kind: doc.SpanCode},
			{TextStart: codeEnd, TextEnd: len(text), Kind: doc.SpanText},
		},
	}}
	if got := lang.DetectBlocks(blocks); got != "de" {
		t.Errorf("DetectBlocks = %q, want de", got)
	}
	plain := []doc.TextBlock{{Kind: doc.TextParagraph, Text: "The service is running and the logs are written to the disk."}}
	if got := lang.DetectBlocks(plain); got != "en" {
		t.Errorf("DetectBlocks without spans = %q, want en", got)
	}
}

func TestDetectDeterministic(t *testing.T) {
	text := "Der Dienst läuft rund um die Uhr. Es sollte eigentlich nichts schiefgehen."
	for range 50 {
		if got := lang.Detect(text); got != "de" {
			t.Fatalf("Detect = %q", got)
		}
	}
}

// TestNonEnglishFixture checks the entropy nonEnglish profile: the README is
// English, the four docs/de files German and the three docs/ja files Japanese.
func TestNonEnglishFixture(t *testing.T) {
	tree := fixtree.Open(t, "edge", "nonEnglish")
	counts := map[string]int{}
	for _, p := range tree.Files(t) {
		path := p.String()
		if !strings.HasSuffix(path, ".md") {
			continue
		}
		got := lang.DetectMarkdown(string(tree.ReadFile(t, p)))
		counts[got]++
		switch {
		case strings.HasPrefix(path, "docs/de/") && got != "de":
			t.Errorf("%s: %q, want de", path, got)
		case strings.HasPrefix(path, "docs/ja/") && got != "ja":
			t.Errorf("%s: %q, want ja", path, got)
		case path == "README.md" && got != "en":
			t.Errorf("%s: %q, want en", path, got)
		}
	}
	if counts["en"] != 1 || counts["de"] != 4 || counts["ja"] != 3 {
		t.Errorf("counts = %v, want 1 en, 4 de, 3 ja", counts)
	}
}
