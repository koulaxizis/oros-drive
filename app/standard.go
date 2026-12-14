package app

// One click for this computer's usual folders (STD-1, orOS USB Drive
// study ΔΓ, Chris 2026-12-14): Documents, Pictures, Music, Videos,
// Downloads and Desktop, the six folders people mirror by hand on
// Windows, are added in one go, and on Linux the orOS disk is shown at
// ~/orOS. The same rules as adding one folder by hand: the whole set is
// weighed against the cloud's free space first (FIT-1, "Add anyway"
// skips it), a folder that is missing, already mirrored or overlaps a
// mirrored one is left out with the reason, and the first pass only
// adds (nothing is deleted on either side).

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/koulaxizis/oros-drive/dropbox"
	"github.com/koulaxizis/oros-drive/vault"
)

// standardNames are the folders, in the order they are added.
var standardNames = []string{"Documents", "Pictures", "Music", "Videos", "Downloads", "Desktop"}

// StandardSkip is a usual folder that was not added, and why.
type StandardSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// StandardResult is what AddStandard did.
type StandardResult struct {
	Added   []string       `json:"added"` // local paths
	Skipped []StandardSkip `json:"skipped,omitempty"`
	Mount   string         `json:"mount,omitempty"` // the folder the orOS disk is now shown at
}

// standardCandidates are this computer's usual folders that exist and
// are not mirrored, or the reason each one is left out.
func (s *Service) standardCandidates() (add []string, skip []StandardSkip) {
	s.mu.Lock()
	pairs := append(s.settings.Folders[:0:0], s.settings.Folders...)
	s.mu.Unlock()
	for _, p := range standardPaths() {
		fi, err := os.Stat(p)
		if err != nil || !fi.IsDir() {
			skip = append(skip, StandardSkip{Path: p, Reason: "missing"})
			continue
		}
		reason := ""
		for _, m := range pairs {
			if samePath(p, m.Local) {
				reason = "mirrored"
				break
			}
			if inside(p, m.Local) || inside(m.Local, p) {
				reason = "overlaps"
				break
			}
		}
		if reason != "" {
			skip = append(skip, StandardSkip{Path: p, Reason: reason})
			continue
		}
		add = append(add, p)
	}
	return add, skip
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// AddStandard mirrors this computer's usual folders (STD-1).
func (s *Service) AddStandard(force bool) (StandardResult, error) {
	var res StandardResult
	if s.Folders != nil {
		return res, errors.New("not on this device")
	}
	s.mu.Lock()
	st, unlocked := s.store(), s.vkey != nil
	s.mu.Unlock()
	if st == nil {
		return res, dropbox.ErrNotConnected
	}
	if !unlocked {
		return res, vault.ErrLocked
	}
	add, skip := s.standardCandidates()
	res.Skipped = skip
	if !force && len(add) > 0 {
		if err := checkFitAll(st, add); err != nil {
			return res, err
		}
	}
	for _, p := range add {
		if _, err := s.AddFolder(p, ""); err != nil {
			res.Skipped = append(res.Skipped, StandardSkip{Path: p, Reason: err.Error()})
			continue
		}
		res.Added = append(res.Added, p)
	}
	if mountSupported && diskWriteBack {
		// Linux: the whole orOS disk at ~/orOS too, unless it is shown
		// somewhere already (the button says so).
		s.mu.Lock()
		chosen := s.settings.Mount != ""
		s.mu.Unlock()
		if m := defaultMount(); !chosen && m != "" {
			if err := s.SetPrefs(Prefs{Mount: &m}); err == nil {
				res.Mount = m
			}
		}
	}
	if len(res.Added) > 0 {
		s.notify()
		s.Kick()
	}
	return res, nil
}
