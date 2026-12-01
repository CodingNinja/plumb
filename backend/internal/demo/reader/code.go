package reader

import (
	"crypto/sha1" //nolint:gosec // G505: a git blob id, not a security hash
	"embed"
	"encoding/hex"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// codeFS holds the source text the demo keeps for the code files its documents mention: copies of the files of
// the fixture repository (fixtures/entropy-small/telltale). A file whose text is not here answers blob_unavailable.
//
//go:embed code
var codeFS embed.FS

// codeFiles lists the paths of the embedded code, sorted.
func codeFiles() []string {
	var out []string
	_ = fs.WalkDir(codeFS, "code", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, strings.TrimPrefix(p, "code/"))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func codeText(p string) ([]byte, bool) {
	b, err := codeFS.ReadFile(path.Join("code", p))
	return b, err == nil
}

// blobOID is the git blob id of data: sha1("blob <n>\0" + data), so content ids look like the real ones.
func blobOID(data []byte) string {
	h := sha1.New() //nolint:gosec // G401: a git object id
	h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// language names the syntax of a file by its extension.
func language(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".swift":
		return "swift"
	case ".c", ".h":
		return "c"
	case ".cpp", ".hpp":
		return "cpp"
	case ".yaml", ".yml":
		return "yaml"
	case ".md":
		return "markdown"
	}
	return ""
}

// symbolLine finds the first line of text that mentions symbol (1-based), or 0.
func symbolLine(text []byte, symbol string) int {
	name := strings.TrimSuffix(symbol, "()")
	if i := strings.LastIndexAny(name, ".:"); i >= 0 {
		name = name[i+1:]
	}
	for i, l := range strings.Split(string(text), "\n") {
		if strings.Contains(l, name) {
			return i + 1
		}
	}
	return 0
}
