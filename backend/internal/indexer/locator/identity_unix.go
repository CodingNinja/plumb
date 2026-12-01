//go:build unix

package locator

import (
	"errors"
	"os"
	"strconv"
	"syscall"
)

var errNoIdentity = errors.New("locator: the file system reports no file identity")

// readIdentity returns (st_dev, st_ino) of path.
func readIdentity(path string) (identity, error) {
	info, err := os.Stat(path)
	if err != nil {
		return identity{}, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return identity{}, errNoIdentity
	}
	return identity{Version: identityVersion, Dev: uint64(st.Dev), ID: strconv.FormatUint(uint64(st.Ino), 16)}, nil //nolint:unconvert,gosec,nolintlint // Dev and Ino widths differ by OS; both are identifiers, not quantities
}
