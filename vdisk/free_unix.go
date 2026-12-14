//go:build unix

package vdisk

import (
	"os"

	"golang.org/x/sys/unix"
)

// freeSpace is the space this user may still fill on dir's disk.
var freeSpace = func(dir string) (int64, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
