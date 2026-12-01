// Package frames decodes CAN frames.
package frames

import "fmt"

// Frame is one CAN frame.
type Frame struct {
	ID      uint32
	Payload []byte
}

// Reader reads frames.
type Reader interface {
	Read() (Frame, error)
}

type ID uint32

const MaxLen = 8

const (
	// ModeFast is the fast mode.
	ModeFast Mode = iota
	ModeSlow
)

var (
	ErrShort = fmt.Errorf("short { frame")
	hidden   = 1
)

type (
	Mode  int
	Pair  struct{ A, B int }
	Thing interface{ Do() }
)

// Decode decodes b.
func Decode(b []byte) (Frame, error) {
	f := func() {}
	_ = f
	return Frame{}, nil
}

// String renders the frame.
func (f *Frame) String() string {
	return fmt.Sprintf("%d", f.ID)
}

func (r Reader[T]) Generic() {}

func TestDecode(t *testing.T) {}
