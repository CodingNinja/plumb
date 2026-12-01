package watch

import (
	"context"
	"fmt"
)

// unavailableBackend stands in where no backend can run in this build.
type unavailableBackend struct {
	name   string
	reason string
}

func (u unavailableBackend) Name() string { return u.name }

func (u unavailableBackend) Available() error { return fmt.Errorf("%w: %s", ErrUnavailable, u.reason) }

func (unavailableBackend) Capabilities() Capabilities { return Capabilities{} }

func (u unavailableBackend) Watch(context.Context, Options) (*Stream, error) {
	return nil, u.Available()
}
