// Command plumb-hook is the Claude Code hook: one small process per event (see internal/hook). Exit code is always 0.
package main

import (
	"context"
	"os"
	"time"

	"plumb.app/backend/internal/hook"
)

func main() {
	os.Exit(hook.Run(context.Background(), &hook.Env{
		DataDir: hook.DataDir(),
		Now:     time.Now,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
	}))
}
