//go:build windows

package mirror

import "golang.org/x/sys/windows"

// diskSize is the size of dir's disk.
func diskSize(dir string) (int64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &all); err != nil {
		return 0, err
	}
	return int64(total), nil
}
