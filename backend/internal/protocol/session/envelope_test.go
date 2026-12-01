package session

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	good := map[string]message{
		`{"jsonrpc":"2.0","id":"1","method":"m"}`:               {ID: "1", Method: "m"},
		`{"jsonrpc":"2.0","method":"n","params":{"a":1}}`:       {Method: "n", Params: []byte(`{"a":1}`)},
		`{"jsonrpc":"2.0","id":"x","method":"m","future":true}`: {ID: "x", Method: "m"},
	}
	for in, want := range good {
		got, err := parse([]byte(in))
		if err != nil || got.ID != want.ID || got.Method != want.Method || string(got.Params) != string(want.Params) {
			t.Errorf("parse(%s) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{
		``, `[]`, `{"jsonrpc":"2.0"}`, `{"id":"1","method":"m"}`,
		`{"jsonrpc":"2.0","id":1,"method":"m"}`, `{"jsonrpc":"2.0","id":null,"method":"m"}`,
		`{"jsonrpc":"2.0","id":"","method":"m"}`, `{"jsonrpc":"2.0","id":"1","method":"m","params":[1]}`,
		`{"jsonrpc":"2.0","id":"1","result":{}}`, `{"jsonrpc":"2.0","id":"1","error":{}}`,
		`{"jsonrpc":"2.0","method":"m","method":"m"}`, "{\"jsonrpc\":\"2.0\",\"method\":\"\xff\"}",
	} {
		if _, err := parse([]byte(in)); !errors.Is(err, errMalformed) {
			t.Errorf("parse(%q) = %v, want errMalformed", in, err)
		}
	}
}
