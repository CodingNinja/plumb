// Package highlight maps a code block's text to the reader's §5.4.9 token set (keyword, string, number,
// comment, type, function, property, plain). It uses tree-sitter highlight queries for the 6 v1 families when
// built with cgo; without cgo, or for any other language, the text is one plain run.
package highlight

import (
	"context"
	"strings"

	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/treesitter"
)

// Token is a highlighted run [StartByte, EndByte) of the code's bytes.
type Token = contract.Token

// Highlight returns the tokens of code in language lang. The tokens never overlap and cover code from its first
// byte to its last, in order; empty code has none. If highlighting fails (a cancelled context, a query error)
// the result is one plain run, because the text must always be readable.
func Highlight(lang contract.Language, code string) []Token {
	toks, err := Default().Highlight(context.Background(), lang, []byte(code))
	if err != nil {
		return plainRun(len(code))
	}
	return toks
}

// Default returns the best highlighter this build has: tree-sitter with cgo, plain runs without.
func Default() contract.Highlighter {
	if h := treesitter.Highlighter(); h != nil {
		return h
	}
	return plainHighlighter{}
}

type plainHighlighter struct{}

func (plainHighlighter) Highlight(_ context.Context, _ contract.Language, src []byte) ([]Token, error) {
	return plainRun(len(src)), nil
}

func plainRun(n int) []Token {
	if n == 0 {
		return []Token{}
	}
	return []Token{{Kind: contract.TokenPlain, StartByte: 0, EndByte: n}}
}

var infoAliases = map[string]contract.Language{
	"ts": contract.TypeScript, "js": contract.JavaScript, "jsx": contract.JavaScript, "mjs": contract.JavaScript,
	"py": contract.Python, "python3": contract.Python, "golang": contract.Go, "rs": contract.Rust,
	"c++": contract.CPP, "cc": contract.CPP, "h": contract.C, "hpp": contract.CPP, "cxx": contract.CPP,
}

// LanguageOfInfo returns the language named by a fenced block's info string (its first word, case-insensitive,
// with the usual short names such as ts, py, rs). Unknown names give "" (plain).
func LanguageOfInfo(info string) contract.Language {
	f := strings.Fields(info)
	if len(f) == 0 {
		return ""
	}
	name := strings.ToLower(strings.Trim(f[0], "{.}"))
	if l, ok := infoAliases[name]; ok {
		return l
	}
	if l := contract.Language(name); l.Validate() == nil {
		return l
	}
	return ""
}
