package demo

import (
	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/reader"
)

func init() { Register(func() host.Area { return reader.New() }) }
