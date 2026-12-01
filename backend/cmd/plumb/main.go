// Command plumb is Plumb's command line (APP_DESIGN 12.5): `mcp`, the stdio MCP bridge to plumbd for coding
// agents (12.2), `version`, and the commands in internal/cli.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"plumb.app/backend/internal/cli"
	"plumb.app/backend/internal/mcp"
	"plumb.app/backend/internal/protocol/gen"
)

// version is the plumb build; the release build sets it with -ldflags.
var version = "dev"

func main() { os.Exit(run()) }

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root := newRoot(os.Stdin, os.Stdout, os.Stderr, os.Getenv)
	root.SetContext(ctx)
	if err := root.Execute(); err != nil {
		var ee *cli.ExitError
		if errors.As(err, &ee) {
			if ee.Msg != "" {
				fmt.Fprintln(os.Stderr, ee.Msg)
			}
			return ee.Code
		}
		fmt.Fprintln(os.Stderr, err)
		if strings.Contains(err.Error(), "unknown") || strings.Contains(err.Error(), "flag") || strings.Contains(err.Error(), "argument") {
			return cli.ExitUsage
		}
		return 1
	}
	return 0
}

func newRoot(in *os.File, out, errOut *os.File, getenv func(string) string) *cobra.Command {
	root := &cobra.Command{Use: "plumb", Short: "Plumb command line", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(out)
	root.SetErr(errOut)
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version and the protocol",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// The version number is the same for every build of a release, so the build names the commit and time
			// it was made from: "is this fixed in what I have installed?" must be answerable.
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "plumb %s%s protocol %s\n", version, buildNote(), gen.ProtocolVersion)
			return err
		},
	})
	var repo, tools, socket string
	mcpCmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve plumbd's knowledge tools to an agent over stdio (MCP)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if socket == "" {
				socket = getenv("PLUMB_SOCKET")
			}
			if tools != string(mcp.ProfileCore) && tools != string(mcp.ProfileAll) && tools != string(mcp.ProfileRead) {
				return fmt.Errorf("--tools must be core, read or all, not %q", tools)
			}
			b, err := mcp.New(&mcp.Config{Socket: socket, Repo: repo, Profile: mcp.Profile(tools), Version: version})
			if err != nil {
				return err
			}
			return b.Run(cmd.Context(), in, out)
		},
	}
	mcpCmd.Flags().StringVar(&repo, "repo", "auto", "repository for calls that name none: auto (the working directory) or a path")
	mcpCmd.Flags().StringVar(&tools, "tools", string(mcp.ProfileCore), "tool profile: core, read (no tools that write) or all")
	mcpCmd.Flags().StringVar(&socket, "socket", "", "plumbd's Unix socket (default: $PLUMB_SOCKET, else <data>/run/plumb.sock)")
	root.AddCommand(mcpCmd)
	root.AddCommand(findingKeyCmd())
	cli.AddCommands(root, cli.DefaultEnv(in, out, errOut, version))
	return root
}

// buildNote is " (build <commit>, <time>)" from the VCS stamp the Go tool puts in the binary, "" when there is none.
// A build from a tree with uncommitted changes says so.
func buildNote() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	var rev, at, dirty string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			at = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = " with uncommitted changes"
			}
		}
	}
	if rev == "" {
		return ""
	}
	if len(rev) > 8 {
		rev = rev[:8]
	}
	if at != "" {
		at = ", committed " + at
	}
	return " (build " + rev + dirty + at + ")"
}
