//go:build unix

package backup

import (
	"os"

	"golang.org/x/sys/unix"
)

// diskFree is the space this user may still fill on dir's disk.
func diskFree(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// closeFile closes a copied file; flush makes them all reach the disk
// at once before the manifest is written (one sync, not one per file:
// a USB disk is slow at many small ones).
func closeFile(f *os.File) error { return f.Close() }

func flush(_ []string) error {
	unix.Sync()
	return nil
}
