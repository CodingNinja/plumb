package main

import (
	"os"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func runCLI(t *testing.T, env map[string]string, args ...string) (string, error) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	root := newRoot(os.Stdin, out, out, func(k string) string { return env[k] })
	root.SetArgs(args)
	runErr := root.Execute()
	b, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b), runErr
}

func TestVersionPrintsVersionAndProtocol(t *testing.T) {
	out, err := runCLI(t, nil, "version")
	if err != nil || !strings.Contains(out, "plumb "+version) || !strings.Contains(out, "protocol "+gen.ProtocolVersion) {
		t.Errorf("version: %q, %v", out, err)
	}
}

func TestMCPRefusesWhatIsNotAUnixSocket(t *testing.T) {
	if _, err := runCLI(t, nil, "mcp", "--socket", "tcp://127.0.0.1:9"); err == nil {
		t.Error("mcp with a tcp socket succeeded")
	}
	if _, err := runCLI(t, map[string]string{"PLUMB_SOCKET": "http://x"}, "mcp"); err == nil {
		t.Error("mcp with an http $PLUMB_SOCKET succeeded")
	}
	if _, err := runCLI(t, map[string]string{"PLUMB_SOCKET": "/tmp/x.sock"}, "mcp", "--tools", "some"); err == nil {
		t.Error("mcp with --tools some succeeded")
	}
}
