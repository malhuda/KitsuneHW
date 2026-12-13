//go:build linux

package linux

import (
	"errors"

	"golang.org/x/sys/unix"
)

// statfs returns total and free (available to unprivileged users) bytes. It is a
// var so tests can replace it without touching a real filesystem.
var statfs = func(path string) (total, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	if st.Bsize <= 0 {
		return 0, 0, errors.New("filesystem reports zero block size")
	}
	size := uint64(st.Bsize)
	return st.Blocks * size, st.Bavail * size, nil
}
