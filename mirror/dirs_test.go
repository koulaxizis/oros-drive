package mirror

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// cloudDirs is the manifest's folder list.
func (e *env) cloudDirs() map[string]vault.DirEntry {
	e.t.Helper()
	r, err := e.browser().FetchManifest()
	if err != nil {
		e.t.Fatal(err)
	}
	return r.Dirs
}

// setDir stands in for orOS making (live) or deleting a folder.
func (e *env) setDir(p string, live bool) {
	e.t.Helper()
	b := e.browser()
	r, err := b.FetchManifest()
	if err != nil {
		e.t.Fatal(err)
	}
	if !r.SetDir(p, live, time.Now()) && !live {
		r.Dirs[p] = vault.DirEntry{M: vault.ISO(time.Now()), X: 1}
	}
	if err := b.Commit(r); err != nil {
		e.t.Fatal(err)
	}
}

func isDir(root, rel string) bool {
	fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && fi.IsDir()
}

func mkdir(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
}

// DIR-M: folders travel both ways, empty ones too, and a deletion of a
// folder travels like a deletion of a file.
func TestFoldersTravelEmptyOnesToo(t *testing.T) {
	e := newEnv(t)
	a, b := e.device("a"), e.device("b")
	la, lb := a.folder("docs", R), b.folder("docs", R)
	write(t, la, "keep.txt", "k")
	mkdir(t, la, "empty/inner")
	a.sync()
	d := e.cloudDirs()
	if !d[R+"/empty"].Live() || !d[R+"/empty/inner"].Live() {
		t.Fatalf("empty folders not listed: %v", d)
	}
	// Listed once: the next passes write nothing.
	rev, _, _ := e.store.Rev(vault.ManifestKey)
	a.sync()
	if now, _, _ := e.store.Rev(vault.ManifestKey); now != rev {
		t.Fatal("an idle pass rewrote the manifest")
	}
	b.sync()
	if !isDir(lb, "empty/inner") {
		t.Fatal("empty folder not made on the other computer")
	}
	// A folder made in orOS comes down.
	e.setDir(R+"/from-orOS", true)
	a.sync()
	if !isDir(la, "from-orOS") {
		t.Fatal("folder made in orOS not made here")
	}
	// Deleted here: tombstones in orOS, gone on the other computer.
	if err := os.RemoveAll(filepath.Join(la, "empty")); err != nil {
		t.Fatal(err)
	}
	a.sync()
	d = e.cloudDirs()
	if d[R+"/empty"].Live() || d[R+"/empty/inner"].Live() {
		t.Fatalf("folders deleted here still live in orOS: %v", d)
	}
	b.sync()
	if isDir(lb, "empty") {
		t.Fatal("folder deleted on a still here on b")
	}
	// Deleted in orOS: gone here.
	e.setDir(R+"/from-orOS", false)
	a.sync()
	if isDir(la, "from-orOS") {
		t.Fatal("folder deleted in orOS still here")
	}
	if _, ok := read(t, la, "keep.txt"); !ok {
		t.Fatal(files(t, la))
	}
}

// A folder deleted here with its files leaves a tombstone, so orOS does
// not keep it empty (the laptop test: orOS-drive-test stayed in orOS).
func TestFolderDeletedWithItsFiles(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "test/a.txt", "a")
	write(t, la, "test/from-orOS/b.txt", "b")
	a.sync()
	e.setDir(R+"/test/from-orOS", true) // orOS made it: listed
	a.sync()
	os.RemoveAll(filepath.Join(la, "test"))
	r := a.sync()
	if r.DeletedRemote != 2 {
		t.Fatalf("%+v", r)
	}
	d := e.cloudDirs()
	for _, p := range []string{R + "/test", R + "/test/from-orOS"} {
		if ent, ok := d[p]; !ok || ent.Live() {
			t.Fatalf("%s not a tombstone: %v", p, d)
		}
	}
}

// Nothing is lost: a tombstone never removes a folder that holds
// something, and a fresh state never removes a folder.
func TestFolderDeletionsAreCareful(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "keep.txt", "k")
	mkdir(t, la, "work")
	a.sync()
	// orOS deletes the folder while a new file is being made in it here.
	e.setDir(R+"/work", false)
	write(t, la, "work/new.txt", "n")
	a.sync()
	if _, ok := read(t, la, "work/new.txt"); !ok {
		t.Fatal("file in a folder deleted in orOS lost")
	}
	if c := e.cloud(); c[R+"/work/new.txt"] != "n" {
		t.Fatal("new file not sent")
	}
	// Another computer that never synced this folder keeps its own
	// folder of that name and lists it again.
	e.setDir(R+"/old", false)
	c := e.device("c")
	lc := c.folder("docs", R)
	mkdir(t, lc, "old")
	c.sync()
	if !isDir(lc, "old") {
		t.Fatal("a fresh state removed a folder")
	}
	if !e.cloudDirs()[R+"/old"].Live() {
		t.Fatal("folder here not listed again")
	}
	// The mirrored folder itself is never removed.
	e.setDir(R, false)
	a.sync()
	if !isDir(la, "") {
		t.Fatal("mirrored folder removed")
	}
}

// An empty mirrored folder (an empty ~/Music) shows in orOS, with its
// parents.
func TestEmptyMirroredFolderShows(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.folder("music", DriveRoot+"/PC/Music")
	a.sync()
	d := e.cloudDirs()
	for _, p := range []string{DriveRoot + "/PC/Music", DriveRoot + "/PC", DriveRoot} {
		if !d[p].Live() {
			t.Fatalf("%s not listed: %v", p, d)
		}
	}
	if _, ok := d[vault.RootPath]; ok {
		t.Fatal("the vault root listed")
	}
}

// Held deletions hold the folder's tombstone too.
func TestHeldDeletionsHoldTheFolder(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.MaxDeletes = 2
	la := a.folder("docs", R)
	write(t, la, "keep.txt", "k")
	for i := 0; i < 4; i++ {
		write(t, la, "big/f"+itoa(i)+".txt", "x")
	}
	a.sync()
	os.RemoveAll(filepath.Join(la, "big"))
	a.sync()
	if ent, ok := e.cloudDirs()[R+"/big"]; ok && !ent.Live() {
		t.Fatal("tombstone written while the deletions wait")
	}
	a.sync("docs")
	if ent, ok := e.cloudDirs()[R+"/big"]; !ok || ent.Live() {
		t.Fatalf("no tombstone after the yes: %v", e.cloudDirs())
	}
}

// LIB-1: a library folder is not listed in orOS.
func TestLibraryFoldersAreNotListed(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "keep.txt", "k")
	mkdir(t, la, "Kiwix/sub")
	a.sync()
	if _, ok := e.cloudDirs()[R+"/Kiwix"]; ok {
		t.Fatal("library folder listed")
	}
}

// POLL-1: a pass says the revision it read or wrote, so a write orOS
// makes during the pass still counts as a change afterwards.
func TestPassSaysTheRevisionItSaw(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	r := a.sync()
	rev, _, _ := e.store.Rev(vault.ManifestKey)
	if r.Rev == "" || r.Rev != rev {
		t.Fatalf("pass rev %q, store %q", r.Rev, rev)
	}
	r = a.sync() // idle: the revision it read
	if r.Rev != rev {
		t.Fatalf("idle pass rev %q, store %q", r.Rev, rev)
	}
	e.put(R+"/b.txt", "b") // orOS writes after the pass
	if now, _, _ := e.store.Rev(vault.ManifestKey); now == r.Rev {
		t.Fatal("orOS's write not seen as a change")
	}
}
