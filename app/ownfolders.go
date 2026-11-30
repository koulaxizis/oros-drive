package app

import (
	"path"
	"sort"
	"strings"

	"github.com/koulaxizis/oros-drive/internal/config"
)

// ownFolders are the orOS folders (relative to the disk, "/") whose
// files are on this computer already: Drive/<device>, and the orOS
// folder of every mirrored folder, wherever it points (also after the
// computer was renamed, or a folder was mirrored outside Drive). The
// Explorer folder never downloads them by itself (KEEP-1, KEEP-OWN),
// so the PC's own files never come back onto the PC a second time.
func ownFolders(s config.Settings) []string {
	var all []string
	add := func(p string) {
		p = strings.Trim(path.Clean("/"+p), "/")
		if p != "" && p != "." {
			all = append(all, p)
		}
	}
	if s.Device != "" {
		add("Drive/" + s.Device)
	}
	for _, f := range s.Folders {
		r := path.Clean("/" + f.Remote)
		if r == "/internal" || !strings.HasPrefix(r, "/internal/") {
			continue // never the whole disk
		}
		add(strings.TrimPrefix(r, "/internal/"))
	}
	sort.Strings(all)
	var out []string
	for _, p := range all {
		if n := len(out); n > 0 && (p == out[n-1] || strings.HasPrefix(p, out[n-1]+"/")) {
			continue // inside one already listed
		}
		out = append(out, p)
	}
	return out
}
