//go:build windows

package backup

import (
	"os"

	"golang.org/x/sys/windows"
)

// diskFree is the space this user may still fill on dir's disk.
func diskFree(dir string) (int64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &all); err != nil {
		return 0, err
	}
	return int64(free), nil
}

// closeFile makes each copied file reach the disk before it is closed
// (Windows has no sync of a whole disk without administrator rights),
// so flush has nothing left to do.
func closeFile(f *os.File) error {
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func flush(_ []string) error { return nil }
