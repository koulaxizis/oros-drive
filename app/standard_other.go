//go:build !windows

package app

import (
	"os"
	"path/filepath"
)

// standardPaths are the usual folders in the home folder (the same
// names orOS USB makes, and most Linux desktops in English).
func standardPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(standardNames))
	for _, n := range standardNames {
		out = append(out, filepath.Join(home, n))
	}
	return out
}
