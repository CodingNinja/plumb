//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// redirectStdio points the process's stdout and stderr (fd 1 and 2) at f.
func redirectStdio(f *os.File) error {
	if err := unix.Dup2(int(f.Fd()), 1); err != nil {
		return err
	}
	return unix.Dup2(int(f.Fd()), 2)
}
