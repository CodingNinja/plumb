package hook

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// The hook builds its frames without importing gen; they must match the catalogue: the hello validates and asks for
// the same major version (the daemon checks only the major), and the method names and door are the generated ones.
func TestHelloComesFromTheGeneratedProtocol(t *testing.T) {
	var frame struct {
		Method string                 `json:"method"`
		Params gen.SessionHelloParams `json:"params"`
	}
	if err := json.Unmarshal([]byte(helloRequest()), &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Method != gen.MethodSessionHello || !strings.HasPrefix(gen.ProtocolVersion, "plumb.v1.") || !strings.HasPrefix(frame.Params.Want.OpsVersion, "plumb.v1") {
		t.Fatalf("hello = %+v", frame)
	}
	if err := frame.Params.Validate(); err != nil {
		t.Fatalf("hello does not validate: %v", err)
	}
	if methodHello != gen.MethodSessionHello || methodPing != gen.MethodSystemPing || methodSessions != gen.MethodAgentsSessions || wsPath != gen.Path || subprotocol != gen.Subprotocol {
		t.Fatal("a hook method or door name drifted from the catalogue")
	}
	var sess struct {
		Params gen.AgentsSessionsParams `json:"params"`
	}
	if err := json.Unmarshal([]byte(rpcRequest("2", methodSessions, map[string]any{"session_id": "s", "repo_path": "/r", "limit": 1})), &sess); err != nil || sess.Params.Validate() != nil {
		t.Fatalf("sessions params: %v %+v", err, sess)
	}
}
