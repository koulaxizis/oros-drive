package app

import (
	"io/fs"
	"path/filepath"
	"sort"

	"github.com/koulaxizis/oros-drive/mirror"
	"github.com/koulaxizis/oros-drive/vault"
)

// FIT-1 (orOS RPP-RT wave RT4, Chris 2026-12-07): before a folder is
// mirrored, what it holds is weighed against the cloud's free space.
// When it would not fit, the folder is not added and the person sees
// the numbers (the folder's size, the free space, the largest files);
// "Add anyway" adds it (some files may already be in the cloud). A
// cloud that does not say its space (Total 0, an error) is not checked.

// NoFitError says a folder is bigger than the cloud's free space.
type NoFitError struct {
	Size    int64      `json:"size"`
	Free    int64      `json:"free"`
	Total   int64      `json:"total"`
	Largest []FileSize `json:"largest"`
	Files   int        `json:"files"`
}

// FileSize is one file of a folder that would not fit.
type FileSize struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (e *NoFitError) Error() string { return "nofit" }

// walkCap stops weighing a huge folder: past it, what was counted is
// already a fair answer.
const walkCap = 500000

// folderSize is what a mirror pass would upload from local: regular
// files, without the names the mirror leaves alone, without links.
func folderSize(local string) (total int64, files int, largest []FileSize) {
	n := 0
	filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p != local && mirror.Ignored(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		// LIB-1: a new folder leaves its library files (.zim, maps,
		// models) here, so they are not weighed either.
		if rel, err := filepath.Rel(local, p); err == nil && p != local && libraryPath(filepath.ToSlash(rel), d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if n++; n > walkCap {
			return fs.SkipAll
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		files++
		rel, _ := filepath.Rel(local, p)
		largest = append(largest, FileSize{Path: filepath.ToSlash(rel), Size: info.Size()})
		if len(largest) > 64 {
			sort.Slice(largest, func(i, j int) bool { return largest[i].Size > largest[j].Size })
			largest = largest[:5]
		}
		return nil
	})
	sort.Slice(largest, func(i, j int) bool { return largest[i].Size > largest[j].Size })
	if len(largest) > 5 {
		largest = largest[:5]
	}
	return total, files, largest
}

// checkFit answers a *NoFitError when local is bigger than st's free space.
func checkFit(st vault.Store, local string) error { return checkFitAll(st, []string{local}) }

// checkFitAll is checkFit for several folders weighed together (STD-1).
func checkFitAll(st vault.Store, dirs []string) error {
	sr, ok := st.(vault.SpaceReader)
	if !ok {
		return nil
	}
	sp, err := sr.Space()
	if err != nil || sp.Total <= 0 {
		return nil
	}
	free := sp.Total - sp.Used
	if free < 0 {
		free = 0
	}
	var size int64
	var files int
	var largest []FileSize
	for _, local := range dirs {
		sz, n, big := folderSize(local)
		size, files = size+sz, files+n
		if len(dirs) > 1 {
			for i := range big {
				big[i].Path = filepath.Base(local) + "/" + big[i].Path
			}
		}
		largest = append(largest, big...)
	}
	sort.Slice(largest, func(i, j int) bool { return largest[i].Size > largest[j].Size })
	if len(largest) > 5 {
		largest = largest[:5]
	}
	if size <= free {
		return nil
	}
	return &NoFitError{Size: size, Free: free, Total: sp.Total, Largest: largest, Files: files}
}

// AddFolderFit is AddFolder after the fit check (force skips it). An
// Android grant (Folders set) is not a path to weigh.
func (s *Service) AddFolderFit(local, name string, force bool) (mirror.Pair, error) {
	if !force && s.Folders == nil && filepath.IsAbs(local) {
		s.mu.Lock()
		st := s.store()
		s.mu.Unlock()
		if st != nil {
			if err := checkFit(st, filepath.Clean(local)); err != nil {
				return mirror.Pair{}, err
			}
		}
	}
	return s.AddFolder(local, name)
}

// libraryPath: a file or folder of a new mirrored folder that stays here
// (LIB-1); a folder counts when everything under it would.
func libraryPath(rel string, dir bool) bool {
	if dir {
		return mirror.LibraryRel(rel + "/.")
	}
	return mirror.LibraryRel(rel)
}
