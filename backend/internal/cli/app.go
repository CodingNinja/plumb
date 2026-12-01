package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/protocol/gen"
)

// Exit codes (APP_DESIGN 12.5).
const (
	ExitFindings    = 1 // findings at or above the threshold
	ExitUsage       = 2
	ExitUnavailable = 3 // plumbd or its index is not available, or an internal failure
	ExitAuth        = 4
)

// ExitError carries the exit code and the plain sentence to print.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

func usageErr(format string, a ...any) error {
	return &ExitError{Code: ExitUsage, Msg: fmt.Sprintf(format, a...)}
}

// notBuilt is what a command whose ops another task is still adding says, rather than faking an answer.
func notBuilt(what, task string) error {
	return &ExitError{Code: ExitUnavailable, Msg: fmt.Sprintf("%s is not built yet: %s adds it.", what, task)}
}

// Env is everything the commands touch outside themselves, so tests can swap it.
type Env struct {
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Getenv  func(string) string
	Home    string                                                   // the user's home folder
	Cwd     func() (string, error)                                   // the working directory
	Exe     string                                                   // path of the running plumb binary
	Dial    func(ctx context.Context, socket string) (Daemon, error) // nil: Dial
	Version string
	// Interactive is true when In is a person at a terminal, so a question can be asked.
	Interactive bool
}

// DefaultEnv is the real process environment.
func DefaultEnv(in io.Reader, out, errOut io.Writer, version string) *Env {
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	return &Env{In: in, Out: out, Err: errOut, Getenv: os.Getenv, Home: home, Cwd: os.Getwd, Exe: exe, Version: version, Interactive: isTerminal(os.Stdin)}
}

type app struct {
	*Env
	socket string
	asJSON bool
}

// AddCommands adds the CLI's commands (everything but version and mcp) to root.
func AddCommands(root *cobra.Command, env *Env) {
	a := &app{Env: env}
	root.PersistentFlags().StringVar(&a.socket, "socket", "", "plumbd's Unix socket (default: $PLUMB_SOCKET, else Plumb's data folder)")
	root.PersistentFlags().BoolVar(&a.asJSON, "json", false, "print machine-readable JSON instead of text")
	for _, c := range []*cobra.Command{
		a.statusCmd(), a.addCmd(), a.searchCmd(), a.docCmd(), a.decisionsCmd(), a.checkCmd(),
		a.contextCmd(), a.authoritativeCmd(), a.docsForCmd(), a.impactCmd(), a.historyCmd(), a.freshnessCmd(), a.instructionsCmd(),
		a.hooksCmd(), a.reviewCmd(), a.annotationsCmd(), a.ledgerCmd(), a.doctorCmd(), a.integrationsCmd(), a.installCmd(),
		a.notBuiltCmd("impl-for <doc>", "Show the code a document describes", "impl-for"),
	} {
		root.AddCommand(c)
	}
}

func (a *app) notBuiltCmd(use, short, name string) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Args: cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error { return notBuilt("plumb "+name, "m89-05") },
	}
}

func (a *app) dial(ctx context.Context) (Daemon, error) {
	sock := a.socket
	if sock == "" {
		sock = DefaultSocket(a.Getenv)
	}
	dial := a.Dial
	if dial == nil {
		dial = Dial
	}
	d, err := dial(ctx, sock)
	if err != nil {
		if errors.Is(err, errUnreachable) {
			return nil, &ExitError{Code: ExitUnavailable, Msg: "Plumb isn't running. Open the Plumb app, then try again. (Looked for it at " + sock + ".)"}
		}
		return nil, &ExitError{Code: ExitUnavailable, Msg: err.Error()}
	}
	return d, nil
}

// call runs one op and decodes the result into out; plumbd's refusals come back as plain sentences.
func (a *app) call(ctx context.Context, d Daemon, method string, params map[string]any, out any) error {
	raw, err := d.Call(ctx, method, params)
	if err != nil {
		var rpc *gen.RPCError
		if errors.As(err, &rpc) {
			code := ExitUnavailable
			if rpc.Data != nil && (rpc.Data.PlumbCode == gen.PlumbCodeForbidden) {
				code = ExitAuth
			}
			if rpc.Code == -32601 {
				return &ExitError{Code: ExitUnavailable, Msg: "This version of Plumb doesn't offer " + method + "."}
			}
			return &ExitError{Code: code, Msg: rpc.Message}
		}
		if errors.Is(err, errUnreachable) {
			return &ExitError{Code: ExitUnavailable, Msg: "Plumb stopped answering. Open the Plumb app, then try again."}
		}
		return &ExitError{Code: ExitUnavailable, Msg: err.Error()}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &ExitError{Code: ExitUnavailable, Msg: "Plumb sent an answer the command line can't read: " + err.Error()}
	}
	return nil
}

// printJSON writes v as indented JSON.
func (a *app) printJSON(v any) error {
	enc := json.NewEncoder(a.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// repoPath is the folder calls act on: --repo, else the working directory.
func (a *app) repoPath(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	return a.Cwd()
}

// clean drops control and invisible characters from repository text before it reaches a terminal, and caps it.
func clean(s string, limit int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			r = ' '
		}
		if n++; n > limit {
			b.WriteString("...")
			break
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
