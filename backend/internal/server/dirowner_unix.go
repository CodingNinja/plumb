//go:build !windows

package server

import (
	"fmt"
	"os"
	"syscall"
)

// requirePrivateDir accepts dir only if the daemon's user owns it and neither its group nor others can reach it.
func requirePrivateDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("socket directory %s is owned by another user", dir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("socket directory %s is accessible to others (mode %v); plumbd does not change an existing directory it did not create: tighten it to 0700 or choose another -socket", dir, info.Mode().Perm())
	}
	return nil
}
