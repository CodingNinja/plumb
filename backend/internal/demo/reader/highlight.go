package reader

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"plumb.app/backend/internal/protocol/gen"
)

// tokenClass maps a chroma token type to the reader's syntax classes (APP_DESIGN §5.4.9); false means plain.
func tokenClass(t chroma.TokenType) (gen.SyntaxToken, bool) {
	switch {
	case t.InCategory(chroma.Comment):
		return gen.SyntaxTokenComment, true
	case t == chroma.KeywordType || t == chroma.NameClass || t == chroma.NameNamespace || t == chroma.NameBuiltin || t == chroma.NameException:
		return gen.SyntaxTokenType, true
	case t.InCategory(chroma.Keyword):
		return gen.SyntaxTokenKeyword, true
	case t.InSubCategory(chroma.LiteralString):
		return gen.SyntaxTokenString, true
	case t.InSubCategory(chroma.LiteralNumber):
		return gen.SyntaxTokenNumber, true
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic || t == chroma.NameDecorator:
		return gen.SyntaxTokenFunction, true
	case t == chroma.NameProperty || t == chroma.NameAttribute || t == chroma.NameTag:
		return gen.SyntaxTokenProperty, true
	}
	return "", false
}

// highlight returns the language the info string names (empty when the language is unknown) and the token spans of
// code, with UTF-8 byte offsets into code. highlights is nil, so absent, for an unknown language.
func highlight(lang, code string) (string, []gen.CodeHighlight) {
	if lang == "" {
		return "", nil
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		return "", nil
	}
	it, err := chroma.Coalesce(lexer).Tokenise(&chroma.TokeniseOptions{State: "root", EnsureLF: false}, code)
	if err != nil {
		return lang, nil
	}
	out := []gen.CodeHighlight{}
	off := 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		n := len(tok.Value)
		if off+n > len(code) {
			n = len(code) - off
		}
		if class, ok := tokenClass(tok.Type); ok && n > 0 {
			if last := len(out) - 1; last >= 0 && out[last].Token == class && int(out[last].End) == off {
				out[last].End = int64(off + n)
			} else {
				out = append(out, gen.CodeHighlight{Start: int64(off), End: int64(off + n), Token: class})
			}
		}
		off += n
	}
	return lang, out
}
