//go:build windows

package vdisk

import (
	"os"

	"golang.org/x/sys/windows"
)

// freeSpace is the space this user may still fill on dir's disk.
var freeSpace = func(dir string) (int64, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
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
