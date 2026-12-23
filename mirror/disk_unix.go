//go:build unix

package mirror

import "golang.org/x/sys/unix"

// diskSize is the size of dir's disk.
func diskSize(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Blocks) * int64(st.Bsize), nil
}
