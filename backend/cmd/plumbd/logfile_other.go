//go:build !unix

package main

import "os"

// redirectStdio is not available here: plumbd logs to stderr and the file instead.
func redirectStdio(*os.File) error { return errNoRedirect }
