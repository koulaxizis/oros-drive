//go:build windows

package app

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// standardPaths are Windows' known folders, where they really are (a
// folder moved to another disk or into OneDrive is found there).
func standardPaths() []string {
	ids := []*windows.KNOWNFOLDERID{windows.FOLDERID_Documents, windows.FOLDERID_Pictures, windows.FOLDERID_Music,
		windows.FOLDERID_Videos, windows.FOLDERID_Downloads, windows.FOLDERID_Desktop}
	home, _ := os.UserHomeDir()
	out := make([]string, 0, len(ids))
	for i, id := range ids {
		p, err := windows.KnownFolderPath(id, 0)
		if err != nil || p == "" {
			p = filepath.Join(home, standardNames[i])
		}
		out = append(out, p)
	}
	return out
}
