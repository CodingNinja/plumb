package demo

import (
	"plumb.app/backend/internal/demo/shell"
)

func init() { Register(shell.New) }
