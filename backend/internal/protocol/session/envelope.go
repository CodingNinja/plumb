package session

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"

	"plumb.app/backend/internal/protocol/gen"
)

// errMalformed marks a frame that is not one valid plumb.v1 JSON-RPC message (close 4400).
var errMalformed = errors.New("malformed message")

// message is one inbound JSON-RPC 2.0 request or notification. The server sends no requests yet (AM1 §5.3), so a
// client response is malformed too.
type message struct {
	ID     string // empty for a notification
	Method string
	Params jsontext.Value
}

type wireMessage struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id,omitzero"`
	Method  string         `json:"method,omitzero"`
	Params  jsontext.Value `json:"params,omitzero"`
	Result  jsontext.Value `json:"result,omitzero"`
	Error   jsontext.Value `json:"error,omitzero"`
}

// parse decodes one text frame. json/v2 rejects invalid UTF-8 and duplicate member names (AM1 §5.2).
func parse(data []byte) (message, error) {
	var w wireMessage
	if err := json.Unmarshal(data, &w); err != nil {
		return message{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	switch {
	case w.JSONRPC != "2.0":
		return message{}, fmt.Errorf("%w: jsonrpc must be \"2.0\"", errMalformed)
	case len(w.Result) > 0 || len(w.Error) > 0:
		return message{}, fmt.Errorf("%w: the server sends no requests, so it takes no responses", errMalformed)
	case w.Method == "":
		return message{}, fmt.Errorf("%w: method is required", errMalformed)
	case len(w.Params) > 0 && w.Params.Kind() != '{':
		return message{}, fmt.Errorf("%w: params must be an object", errMalformed)
	}
	m := message{Method: w.Method, Params: w.Params}
	if len(w.ID) > 0 {
		if w.ID.Kind() != '"' {
			return message{}, fmt.Errorf("%w: request ids are strings in plumb.v1", errMalformed)
		}
		if err := json.Unmarshal(w.ID, &m.ID); err != nil {
			return message{}, fmt.Errorf("%w: %w", errMalformed, err)
		}
		if m.ID == "" {
			return message{}, fmt.Errorf("%w: a request id must not be empty", errMalformed)
		}
	}
	return m, nil
}

type response struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      string        `json:"id"`
	Result  any           `json:"result,omitzero"`
	Error   *gen.RPCError `json:"error,omitzero"`
}

type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

func encode(v any) ([]byte, error) { return json.Marshal(v, json.Deterministic(true)) }

func encodeResult(id string, result any) ([]byte, error) {
	return encode(&response{JSONRPC: "2.0", ID: id, Result: result})
}

func encodeError(id string, rpcErr *gen.RPCError) ([]byte, error) {
	return encode(&response{JSONRPC: "2.0", ID: id, Error: rpcErr})
}

func encodeNotification(method string, params any) ([]byte, error) {
	return encode(&notification{JSONRPC: "2.0", Method: method, Params: params})
}
