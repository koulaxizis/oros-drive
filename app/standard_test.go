//go:build !windows

package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/oros-drive/vault"
)

// STD-1: one click adds the usual folders that exist and are not
// mirrored, weighed together first; the rest is listed with the reason.
func TestUsualFoldersInOneClick(t *testing.T) {
	s, dir := newService(t)
	home := filepath.Join(dir, "home")
	t.Setenv("HOME", home)
	for _, n := range []string{"Documents", "Pictures", "Music", "Downloads", "Desktop"} { // no Videos
		os.MkdirAll(filepath.Join(home, n), 0o755)
	}
	os.WriteFile(filepath.Join(home, "Music", "song.wav"), make([]byte, 80), 0o644)
	os.WriteFile(filepath.Join(home, "Pictures", "a.jpg"), make([]byte, 60), 0o644)
	st := &spaceStore{DirStore: vault.NewDirStore(filepath.Join(dir, "cloud")), sp: vault.Space{Used: 1900, Total: 2000}}
	s.Store = st
	if _, err := s.AddStandard(false); !errors.Is(err, vault.ErrLocked) && err == nil {
		t.Fatal("added while locked")
	}
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	// Desktop is already mirrored by hand.
	if _, err := s.AddFolder(filepath.Join(home, "Desktop"), ""); err != nil {
		t.Fatal(err)
	}
	add, skip := s.standardCandidates()
	if len(add) != 4 || len(skip) != 2 {
		t.Fatalf("candidates %v skipped %+v", add, skip)
	}
	// 140 bytes together, 100 free: nothing is added.
	_, err := s.AddStandard(false)
	var nf *NoFitError
	if !errors.As(err, &nf) || nf.Size != 140 || nf.Largest[0].Path != "Music/song.wav" {
		t.Fatalf("want NoFitError, got %v %+v", err, nf)
	}
	if len(s.settings.Folders) != 1 {
		t.Fatal("added although the set does not fit")
	}
	res, err := s.AddStandard(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 4 || len(s.settings.Folders) != 5 {
		t.Fatalf("%+v", res)
	}
	reasons := map[string]string{}
	for _, k := range res.Skipped {
		reasons[filepath.Base(k.Path)] = k.Reason
	}
	if reasons["Videos"] != "missing" || reasons["Desktop"] != "mirrored" {
		t.Fatalf("%+v", res.Skipped)
	}
	if want := filepath.Join(home, "orOS"); mountSupported && (res.Mount != want || s.settings.Mount != want) {
		t.Fatalf("mount %q %q", res.Mount, s.settings.Mount)
	}
	// A second click adds nothing more.
	if res, err := s.AddStandard(false); err != nil || len(res.Added) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}
