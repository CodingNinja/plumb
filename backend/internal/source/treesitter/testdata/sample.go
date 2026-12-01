// Package sample is a sample.
package sample

import "fmt"

// MaxTrim is the largest trim.
const MaxTrim = 64

const (
	// Low is the low level.
	Low = iota
	high
)

var registry = map[string]int{}

// Engine trims things.
type Engine struct {
	// Level is the current level.
	Level int
	cache map[string]int
}

// Trimmer is anything that trims.
type Trimmer interface {
	Apply(amount int) int
}

// Level is a trim level.
type Level int

// NewEngine returns an engine.
func NewEngine(level int) *Engine {
	return &Engine{Level: level}
}

// Apply applies a trim.
func (e *Engine) Apply(amount int) int {
	return e.Level + amount
}

func (e Engine) reset() {
	fmt.Println("reset")
}

/* helper is a block-commented helper. */
func helper[T any](v T) T { return v }
