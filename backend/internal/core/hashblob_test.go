package core

import "testing"

// The expected ids were printed once by `git hash-object --stdin` (git 2.x) in throwaway repositories made with
// `git init --object-format=sha1` and `--object-format=sha256`, outside this repository.
func TestHashBlobMatchesGitHashObject(t *testing.T) {
	const doc = "# Plumb\n\nHello, world.\n"
	cases := []struct {
		name string
		algo HashAlgo
		data string
		want string
	}{
		{"sha1 empty", HashSHA1, "", "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"},
		{"sha1 doc", HashSHA1, doc, "fb2ea043b9f1da3baf2f4a794da0f9f8bd63121e"},
		{"sha256 empty", HashSHA256, "", "473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813"},
		{"sha256 doc", HashSHA256, doc, "ac9c5b484624a3c842ce5ce1d3107dc4ff8eadce18150954cb9d03dbc443ebd0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := HashBlob(c.algo, []byte(c.data))
			want, err := ParseContentOID(c.want)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("HashBlob = %s, want %s", got, want)
			}
			if got.Algo() != c.algo {
				t.Fatalf("Algo = %d, want %d", got.Algo(), c.algo)
			}
		})
	}
}

func TestHashBlobUnknownAlgo(t *testing.T) {
	if got := HashBlob(0, []byte("x")); !got.IsZero() {
		t.Fatalf("HashBlob(0) = %s, want zero", got)
	}
	if got := HashBlob(3, nil); !got.IsZero() {
		t.Fatalf("HashBlob(3) = %s, want zero", got)
	}
}
