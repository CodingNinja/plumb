package lang

import "strings"

// language is a Latin-script language and its stop words: frequent function
// words, chosen so that most are NOT valid words of the other six languages
// (shared words such as "a", "en", "me", "die", "was" are left out).
type language struct {
	tag   string
	words map[string]struct{}
	// marks are letters that identify the language among the seven; each
	// counts as one extra hit.
	marks string
}

func (l *language) score(words []string) float64 {
	hits := 0
	for _, w := range words {
		if _, ok := l.words[w]; ok {
			hits++
		}
		if l.marks != "" && strings.ContainsAny(w, l.marks) {
			hits++
		}
	}
	return float64(hits)
}

func newLanguage(tag, marks, words string) language {
	m := make(map[string]struct{})
	for w := range strings.FieldsSeq(words) {
		m[w] = struct{}{}
	}
	return language{tag: tag, words: m, marks: marks}
}

// languages is ordered by tag; scoring does not depend on the order except
// for ties, which fall to Unknown through the margin rule.
var languages = []language{
	newLanguage("de", "äöüß", `der das und ist nicht ein eine einen einem einer eines zu mit auf für von dem den des im
		es sich auch auf aus bei nach noch nur oder aber wenn wird werden wurde sind sollte sollten eigentlich
		ich wir sie ihr wie dass dieser diese dieses rund um uhr noch schon sehr mehr kann können muss müssen
		hier dann doch immer wird hat haben war waren gibt über unter zwischen durch ohne gegen bis`),
	newLanguage("en", "", `the and is are of to in that it for with as this on be by or an at from not have has was were
		will would should can could must your you we they their there which what when where how all any each if but
		then than so do does did been being into out up our its these those more most only also use used using
		about after before because between without one two`),
	newLanguage("es", "ñ", `el la los las del y es en un una unos unas que por con para como pero más este esta estos
		estas su sus se lo al muy también sin sobre entre cuando donde está están ser fue son hay tiene
		tienen hacer todo todos puede pueden debe deben nuestro nuestra`),
	newLanguage("fr", "çœèêëàâùûîô", `le la les des du de et est un une dans que qui pour avec sur pas ne ce cette ces
		son sa ses au aux ou où mais plus très aussi sans sous entre comme nous vous ils elles être avoir sont
		était fait peut peuvent doit doivent notre votre leur leurs tout tous toutes`),
	newLanguage("it", "", `il lo gli le dei delle della del di e è un una uno che per con su non come ma più questo questa
		questi queste suo sua suoi loro anche senza sopra tra fra quando dove sono era fatto può possono
		deve devono nostro nostra tutto tutti molto nel nella nei nelle sul sulla`),
	newLanguage("nl", "ĳ", `de het een en van is niet dat die dit deze voor met op te zijn er maar ook als aan bij naar uit
		over om dan nog wel kan kunnen moet moeten wordt worden werd heeft hebben was waren zonder tussen hun
		onze ons uw jij wij zij ze hij zich door tot`),
	newLanguage("pt", "ãõ", `o a os as um uma uns umas do da dos das de e é em no na nos nas que por para com como mas mais
		este esta estes estas seu sua seus suas se ao aos muito também sem sobre entre quando onde está estão
		ser foi são há tem têm fazer tudo todos pode podem deve devem nosso nossa não`),
}
