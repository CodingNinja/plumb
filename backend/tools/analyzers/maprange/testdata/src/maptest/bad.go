package maptest

import (
	"fmt"
	"io"
	"strings"
)

// Unsorted appends keys in map order.
func Unsorted(m map[string]int) []string {
	var keys []string
	for k := range m { // want `range over a map appends to keys without sorting it afterwards`
		keys = append(keys, k)
	}
	return keys
}

// Printed writes in map order.
func Printed(w io.Writer, m map[string]int) {
	for k, v := range m { // want `range over a map writes output with Fprintf`
		fmt.Fprintf(w, "%s=%d\n", k, v)
	}
}

// Joined concatenates in map order.
func Joined(m map[string]int) string {
	s := ""
	for k := range m { // want `range over a map concatenates a string`
		s += k
	}
	return s
}

// Built writes into a builder in map order.
func Built(m map[string]int) string {
	var b strings.Builder
	for k := range m { // want `range over a map writes output with WriteString`
		b.WriteString(k)
	}
	return b.String()
}

// Yielded hands values to an iterator in map order.
func Yielded(m map[string]int) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m { // want `range over a map calls the function value yield`
			if !yield(k) {
				return
			}
		}
	}
}

// Sent sends in map order.
func Sent(m map[string]int, ch chan<- string) {
	for k := range m { // want `range over a map sends on a channel`
		ch <- k
	}
}
