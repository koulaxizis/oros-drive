package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/oros-drive/vault"
)

// a store that tells its space (as Dropbox's users/get_space_usage does)
type spaceStore struct {
	*vault.DirStore
	sp  vault.Space
	err error
}

func (s *spaceStore) Space() (vault.Space, error) { return s.sp, s.err }

// FIT-1: a folder bigger than the cloud's free space is not added (and
// nothing starts uploading) until the person says "Add anyway".
func TestFolderBiggerThanTheFreeSpaceWaitsForAnyway(t *testing.T) {
	s, dir := newService(t)
	st := &spaceStore{DirStore: vault.NewDirStore(filepath.Join(dir, "cloud")), sp: vault.Space{Used: 1900, Total: 2000}}
	s.Store = st
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(dir, "Song")
	os.MkdirAll(filepath.Join(song, "Media"), 0o755)
	os.WriteFile(filepath.Join(song, "Song.rpp"), make([]byte, 40), 0o644)
	os.WriteFile(filepath.Join(song, "Media", "vox.wav"), make([]byte, 90), 0o644)
	os.WriteFile(filepath.Join(song, "Media", "vox.wav.tmp"), make([]byte, 5000), 0o644) // never uploaded
	os.WriteFile(filepath.Join(song, "Thumbs.db"), make([]byte, 5000), 0o644)
	_, err := s.AddFolderFit(song, "", false)
	var nf *NoFitError
	if !errors.As(err, &nf) {
		t.Fatalf("want NoFitError, got %v", err)
	}
	if nf.Size != 130 || nf.Free != 100 || nf.Total != 2000 || nf.Files != 2 || len(nf.Largest) != 2 || nf.Largest[0].Path != "Media/vox.wav" || nf.Largest[0].Size != 90 {
		t.Fatalf("numbers: %+v", nf)
	}
	if len(s.settings.Folders) != 0 {
		t.Fatal("added although it does not fit")
	}
	if _, err := s.AddFolderFit(song, "", true); err != nil {
		t.Fatal(err)
	}
	if len(s.settings.Folders) != 1 {
		t.Fatal("Add anyway did not add it")
	}
}

func TestFolderThatFitsOrUnknownSpaceIsAdded(t *testing.T) {
	for _, st := range []vault.Space{{Used: 10, Total: 100000}, {Used: 5}} {
		s, dir := newService(t)
		s.Store = &spaceStore{DirStore: vault.NewDirStore(filepath.Join(dir, "cloud")), sp: st}
		if err := s.Unlock(pass, true); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, "F")
		os.MkdirAll(f, 0o755)
		os.WriteFile(filepath.Join(f, "a"), make([]byte, 500), 0o644)
		if _, err := s.AddFolderFit(f, "", false); err != nil {
			t.Fatalf("%+v: %v", st, err)
		}
	}
	// the cloud cannot say: added
	s, dir := newService(t)
	s.Store = &spaceStore{DirStore: vault.NewDirStore(filepath.Join(dir, "cloud")), err: errors.New("offline")}
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "F")
	os.MkdirAll(f, 0o755)
	if _, err := s.AddFolderFit(f, "", false); err != nil {
		t.Fatal(err)
	}
}

// The settings page gets the numbers, and "force" adds the folder.
func TestSettingsPageSaysWhyAFolderWasNotAdded(t *testing.T) {
	s, dir := newService(t)
	s.Store = &spaceStore{DirStore: vault.NewDirStore(filepath.Join(dir, "cloud")), sp: vault.Space{Used: 100, Total: 110}}
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	u := &UI{S: s, Token: "tok", Port: 47811}
	f := filepath.Join(dir, "Song")
	os.MkdirAll(f, 0o755)
	os.WriteFile(filepath.Join(f, "big.wav"), make([]byte, 64), 0o644)
	body, _ := json.Marshal(map[string]any{"path": f})
	w := do(u, "POST", "/api/folders/add", string(body), true, true, "")
	var out struct {
		Error string     `json:"error"`
		Fit   NoFitError `json:"fit"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 400 || out.Error != "nofit" || out.Fit.Size != 64 || out.Fit.Free != 10 || len(out.Fit.Largest) != 1 || out.Fit.Largest[0].Path != "big.wav" {
		t.Fatal(w.Code, w.Body.String())
	}
	body, _ = json.Marshal(map[string]any{"path": f, "force": true})
	if w = do(u, "POST", "/api/folders/add", string(body), true, true, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

// LIB-1: a new folder is weighed without its library files, which stay here.
func TestFolderIsWeighedWithoutLibraries(t *testing.T) {
	dir := t.TempDir()
	for rel, n := range map[string]int{"report.txt": 10, "wiki.zim": 1000, "Kiwix/a.bin": 1000, "models/m.gguf": 1000} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if total, files, _ := folderSize(dir); total != 10 || files != 1 {
		t.Fatalf("weighed %d bytes in %d files, want 10 in 1", total, files)
	}
}
