package mirror

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// One vault key for the whole package: deriving it takes 600k PBKDF2
// rounds.
var (
	keyOnce sync.Once
	keyDoc  []byte
	keys    *vault.Keys
)

const testPass = "mirror test passphrase"

type env struct {
	t     *testing.T
	store *vault.DirStore
	root  string
	pass  *vault.Passphrase
}

func newEnv(t *testing.T) *env {
	keyOnce.Do(func() {
		var err error
		keyDoc, keys, err = vault.NewKeyFile(vault.NewPassphrase(testPass))
		if err != nil {
			panic(err)
		}
	})
	root := t.TempDir()
	st := vault.NewDirStore(filepath.Join(root, "cloud"))
	if _, err := st.Put(vault.KeyFileKey, keyDoc, vault.CreateOnly); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, store: st, root: root}
}

// device is one computer mirroring folders into the shared vault.
type device struct {
	*Engine
	name   string
	env    *env
	pairs  []Pair
	events []Event
	last   *Result
}

func (e *env) device(name string) *device {
	d := &device{env: e, name: name}
	dir := filepath.Join(e.root, name)
	d.Engine = &Engine{
		Vault:    vault.New(e.store, nil).WithKeys(keys),
		StateDir: filepath.Join(dir, "state"),
		Trash:    &DirTrash{Root: filepath.Join(dir, "trash")},
		Opt:      Options{StableAfter: -1, ChurnEvery: -1, ConflictWait: -1, UploadFor: -1},
	}
	d.Log = func(ev Event) { d.events = append(d.events, ev) }
	return d
}

func (d *device) folder(id, remote string) string {
	local := filepath.Join(d.env.root, d.name+"-"+id)
	if err := os.MkdirAll(local, 0o755); err != nil {
		d.env.t.Fatal(err)
	}
	d.pairs = append(d.pairs, Pair{ID: id, Local: local, Remote: remote})
	return local
}

// sync runs a pass; each approve is "id" (the set the last pass held
// for that folder) or "id=sig".
func (d *device) sync(approve ...string) *Result {
	d.env.t.Helper()
	ap := map[string]string{}
	for _, a := range approve {
		id, sig, ok := strings.Cut(a, "=")
		if !ok && d.last != nil && d.last.Folders[id] != nil {
			sig = d.last.Folders[id].HeldSig
		}
		ap[id] = sig
	}
	r, err := d.Sync(d.pairs, ap)
	if err != nil {
		d.env.t.Fatalf("sync: %v", err)
	}
	d.last = r
	return r
}

// browser stands in for orOS: it edits the vault directly.
func (e *env) browser() *vault.Vault {
	if e.pass == nil {
		e.pass = vault.NewPassphrase(testPass)
	}
	return vault.New(e.store, e.pass).WithKeys(keys)
}

func (e *env) cloud() map[string]string {
	e.t.Helper()
	r, err := e.browser().FetchManifest()
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for p, ent := range r.Files {
		b, err := e.browser().Download(ent)
		if err != nil {
			e.t.Fatalf("%s: %v", p, err)
		}
		out[p] = string(b)
	}
	return out
}

func (e *env) put(path, text string) {
	e.t.Helper()
	if err := e.browser().PutFiles(map[string]vault.File{path: {Data: []byte(text)}}, nil); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) del(path string) {
	e.t.Helper()
	if err := e.browser().PutFiles(nil, []string{path}); err != nil {
		e.t.Fatal(err)
	}
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// Each write gets a distinct time, as a real edit would.
	bump(t, p)
}

var clock = time.Now().Add(-time.Hour)

func bump(t *testing.T, p string) {
	clock = clock.Add(time.Second)
	if err := os.Chtimes(p, clock, clock); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

func files(t *testing.T, root string) []string {
	var out []string
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

const R = DriveRoot + "/PC/Docs"

func TestUploadThenSecondDeviceDownloads(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "report.txt", "quarterly")
	write(t, la, "sub/deep/photo.jpg", "jpeg")
	r := a.sync()
	if r.Uploaded != 2 {
		t.Fatalf("uploaded %d", r.Uploaded)
	}
	c := e.cloud()
	if c[R+"/report.txt"] != "quarterly" || c[R+"/sub/deep/photo.jpg"] != "jpeg" {
		t.Fatalf("cloud %v", c)
	}
	b := e.device("b")
	lb := b.folder("docs", R)
	if r := b.sync(); r.Downloaded != 2 || r.Uploaded != 0 {
		t.Fatalf("b: %+v", r)
	}
	if got, _ := read(t, lb, "sub/deep/photo.jpg"); got != "jpeg" {
		t.Fatal(got)
	}
}

func TestIdlePassWritesNothing(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	a.sync()
	rev, _, _ := e.store.Rev(vault.ManifestKey)
	r := a.sync()
	r2 := a.sync()
	if r.Uploaded+r.Downloaded+r2.Uploaded+r2.Downloaded != 0 {
		t.Fatalf("idle passes moved files: %+v %+v", r, r2)
	}
	if now, _, _ := e.store.Rev(vault.ManifestKey); now != rev {
		t.Fatal("an idle pass rewrote the manifest")
	}
}

func TestOwnDownloadsAreNotUploadedAgain(t *testing.T) {
	e := newEnv(t)
	e.put(R+"/from-oros.txt", "hello")
	a := e.device("a")
	a.folder("docs", R)
	if r := a.sync(); r.Downloaded != 1 {
		t.Fatalf("%+v", r)
	}
	rev, _, _ := e.store.Rev(vault.ManifestKey)
	if r := a.sync(); r.Uploaded != 0 {
		t.Fatalf("own write uploaded: %+v", r)
	}
	if now, _, _ := e.store.Rev(vault.ManifestKey); now != rev {
		t.Fatal("manifest rewritten")
	}
}

func TestEditsFlowBothWays(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "v1")
	a.sync()
	write(t, la, "a.txt", "v2 local")
	if r := a.sync(); r.Uploaded != 1 {
		t.Fatalf("%+v", r)
	}
	if e.cloud()[R+"/a.txt"] != "v2 local" {
		t.Fatal("not uploaded")
	}
	e.put(R+"/a.txt", "v3 from orOS")
	if r := a.sync(); r.Downloaded != 1 {
		t.Fatalf("%+v", r)
	}
	if got, _ := read(t, la, "a.txt"); got != "v3 from orOS" {
		t.Fatal(got)
	}
}

func TestDeletesFlowBothWaysAndLocalGoesToTrash(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "keep.txt", "k")
	write(t, la, "gone-here.txt", "x")
	write(t, la, "old/gone-there.txt", "y")
	a.sync()
	os.Remove(filepath.Join(la, "gone-here.txt"))
	e.del(R + "/old/gone-there.txt")
	r := a.sync()
	if r.DeletedRemote != 1 || r.DeletedLocal != 1 {
		t.Fatalf("%+v", r)
	}
	c := e.cloud()
	if _, ok := c[R+"/gone-here.txt"]; ok {
		t.Fatal("cloud still has the file deleted here")
	}
	if _, ok := read(t, la, "old/gone-there.txt"); ok {
		t.Fatal("local still has the file deleted in orOS")
	}
	// DIR-M: the emptied folder stays, as it does in orOS; only orOS's
	// tombstone takes it away (TestFoldersTravelEmptyOnesToo).
	if _, err := os.Stat(filepath.Join(la, "old")); err != nil {
		t.Fatal("emptied folder removed without a tombstone")
	}
	tr := files(t, a.Trash.(*DirTrash).Root)
	if len(tr) != 1 || !strings.HasSuffix(tr[0], "Docs/old/gone-there.txt") {
		t.Fatalf("trash %v", tr)
	}
}

func TestConflictKeepsBothVersionsOnce(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "plan.md", "base")
	a.sync()
	write(t, la, "plan.md", "local edit")
	e.put(R+"/plan.md", "orOS edit")
	r := a.sync()
	if r.Conflicts != 1 {
		t.Fatalf("%+v", r)
	}
	if got, _ := read(t, la, "plan.md"); got != "local edit" {
		t.Fatal("local lost its path:", got)
	}
	fs := files(t, la)
	if len(fs) != 2 || !strings.HasPrefix(fs[0], "plan (conflict ") || !strings.HasSuffix(fs[0], ").md") {
		t.Fatalf("files %v", fs)
	}
	if got, _ := read(t, la, fs[0]); got != "orOS edit" {
		t.Fatal(got)
	}
	c := e.cloud()
	if c[R+"/plan.md"] != "local edit" || c[R+"/"+fs[0]] != "orOS edit" {
		t.Fatalf("cloud %v", c)
	}
	if r := a.sync(); r.Conflicts+r.Uploaded+r.Downloaded != 0 {
		t.Fatalf("not quiet after the conflict: %+v", r)
	}
}

func TestEditBeatsDelete(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "x.txt", "base")
	write(t, la, "y.txt", "base")
	a.sync()
	// x: deleted here, edited in orOS -> the edit comes back.
	os.Remove(filepath.Join(la, "x.txt"))
	e.put(R+"/x.txt", "edited in orOS")
	// y: edited here, deleted in orOS -> goes back up.
	write(t, la, "y.txt", "edited here")
	e.del(R + "/y.txt")
	a.sync()
	if got, _ := read(t, la, "x.txt"); got != "edited in orOS" {
		t.Fatal("x:", got)
	}
	if e.cloud()[R+"/y.txt"] != "edited here" {
		t.Fatal("y not restored in the cloud")
	}
}

func TestFirstSyncNeverDeletes(t *testing.T) {
	e := newEnv(t)
	e.put(R+"/cloud-only.txt", "c")
	e.put(R+"/both.txt", "cloud version")
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "local-only.txt", "l")
	write(t, la, "both.txt", "local version")
	r := a.sync()
	if r.DeletedLocal+r.DeletedRemote != 0 {
		t.Fatalf("%+v", r)
	}
	c := e.cloud()
	if c[R+"/cloud-only.txt"] != "c" || c[R+"/local-only.txt"] != "l" || c[R+"/both.txt"] != "local version" {
		t.Fatalf("cloud %v", c)
	}
	if got, _ := read(t, la, "cloud-only.txt"); got != "c" {
		t.Fatal(got)
	}
	if len(files(t, la)) != 4 { // + the conflict copy of both.txt
		t.Fatal(files(t, la))
	}
}

func TestManyDeletionsWaitForYes(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.MaxDeletes = 5
	la := a.folder("docs", R)
	for i := 0; i < 8; i++ {
		write(t, la, "f"+itoa(i)+".txt", "x")
	}
	a.sync()
	for i := 0; i < 8; i++ {
		os.Remove(filepath.Join(la, "f"+itoa(i)+".txt"))
	}
	r := a.sync()
	if st := r.Folders["docs"]; st.State != StateHeld || st.HeldDeletes != 8 || r.DeletedRemote != 0 {
		t.Fatalf("%+v %+v", r, st)
	}
	if st := r.Folders["docs"]; len(st.Held) != 8 || st.Held[0] != (HeldDelete{Path: "f0.txt", In: "here"}) || st.HeldSig == "" {
		t.Fatalf("held list %+v", st.Held)
	}
	if len(e.cloud()) != 8 {
		t.Fatal("held deletions reached the cloud")
	}
	// A yes to another set (the list changed after the page showed it)
	// carries out nothing.
	if r := a.sync("docs=0123"); r.DeletedRemote != 0 || r.Folders["docs"].State != StateHeld {
		t.Fatalf("%+v", r)
	}
	if r := a.sync("docs"); r.DeletedRemote != 8 || r.Folders["docs"].State != StateOK {
		t.Fatalf("%+v", r)
	}
	if len(e.cloud()) != 0 {
		t.Fatal(e.cloud())
	}
}

// The held list says where each file was deleted, and one more deletion
// makes a new set that an approval of the old one does not cover.
func TestHeldListSaysWhereAndPinsTheSet(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.MaxDeletes = 2
	la := a.folder("docs", R)
	for i := 0; i < 6; i++ {
		write(t, la, "f"+itoa(i)+".txt", "x")
	}
	a.sync()
	e.del(R + "/f0.txt")
	for i := 1; i < 4; i++ {
		os.Remove(filepath.Join(la, "f"+itoa(i)+".txt"))
	}
	r := a.sync()
	st := r.Folders["docs"]
	want := []HeldDelete{{"f0.txt", "oros"}, {"f1.txt", "here"}, {"f2.txt", "here"}, {"f3.txt", "here"}}
	if st.State != StateHeld || st.HeldDeletes != 4 || len(st.Held) != 4 {
		t.Fatalf("%+v", st)
	}
	for i := range want {
		if st.Held[i] != want[i] {
			t.Fatalf("held %+v", st.Held)
		}
	}
	old := st.HeldSig
	os.Remove(filepath.Join(la, "f4.txt"))
	if r := a.sync("docs=" + old); r.DeletedRemote+r.DeletedLocal != 0 || r.Folders["docs"].HeldDeletes != 5 {
		t.Fatalf("an old yes carried out a new set: %+v", r)
	}
	if r := a.sync("docs"); r.DeletedRemote != 4 || r.DeletedLocal != 1 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(la, "f0.txt")); !os.IsNotExist(err) {
		t.Fatal("f0.txt deleted in orOS stayed here")
	}
}

func TestMissingFolderTouchesNothing(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	a.sync()
	os.RemoveAll(la) // an unplugged disk
	r := a.sync()
	if r.Folders["docs"].State != StateMissing || len(e.cloud()) != 1 {
		t.Fatalf("%+v %v", r.Folders["docs"], e.cloud())
	}
}

func TestResetVaultStops(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	a.sync()
	e.store.Delete(vault.ManifestKey)
	r := a.sync()
	if r.Folders["docs"].State != StateReset {
		t.Fatalf("%+v", r.Folders["docs"])
	}
	if _, ok := read(t, la, "a.txt"); !ok {
		t.Fatal("local file removed")
	}
	if rev, ok, _ := e.store.Rev(vault.ManifestKey); ok {
		t.Fatal("manifest re-created", rev)
	}
}

func TestFileStillBeingWrittenWaits(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.StableAfter = time.Hour
	la := a.folder("docs", R)
	os.WriteFile(filepath.Join(la, "growing.iso"), []byte("part"), 0o644)
	r := a.sync()
	if r.Uploaded != 0 || !r.Busy {
		t.Fatalf("%+v", r)
	}
}

func TestIgnoredNamesStayPut(t *testing.T) {
	e := newEnv(t)
	e.put(R+"/~$report.docx", "word lock made in orOS")
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "~$budget.xlsx", "lock")
	write(t, la, ".orosdrive-abc", "half download")
	write(t, la, "movie.mp4.part", "partial")
	write(t, la, "real.txt", "real")
	a.sync()
	a.sync()
	c := e.cloud()
	if len(c) != 2 || c[R+"/real.txt"] != "real" || c[R+"/~$report.docx"] == "" {
		t.Fatalf("cloud %v", c)
	}
	if _, ok := read(t, la, "~$report.docx"); ok {
		t.Fatal("ignored cloud file downloaded")
	}
}

func TestCloudFileInsideIgnoredFolderStays(t *testing.T) {
	e := newEnv(t)
	e.put(R+"/.Trash-1000/files/x.txt", "someone's trash")
	a := e.device("a")
	a.folder("docs", R)
	a.sync()
	a.sync()
	if len(e.cloud()) != 1 {
		t.Fatal("the cloud file inside an ignored folder was deleted")
	}
}

func TestNonUTF8NamesAreLeftAlone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux allows such names")
	}
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "ok.txt", "ok")
	write(t, la, "bad\xff.txt", "latin-1 name")
	r := a.sync()
	a.sync()
	if r.Uploaded != 1 || len(r.Folders["docs"].Skipped) != 1 || len(e.cloud()) != 1 {
		t.Fatalf("%+v %v", r, e.cloud())
	}
	if _, ok := read(t, la, "bad\xff.txt"); !ok {
		t.Fatal("the file was moved")
	}
}

// raceStore lets another device commit between this device's manifest
// read and its write, once.
type raceStore struct {
	*vault.DirStore
	once  sync.Once
	other func()
}

func (s *raceStore) Put(key string, data []byte, mode vault.PutMode) (string, error) {
	if key == vault.ManifestKey {
		s.once.Do(s.other)
	}
	return s.DirStore.Put(key, data, mode)
}

func TestConcurrentWriterIsNeverOverwritten(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	a.sync()
	rs := &raceStore{DirStore: e.store}
	rs.other = func() {
		e.put(R+"/a.txt", "changed in orOS meanwhile")
		e.put("/internal/Notes/n.md", "note")
	}
	a.Vault = vault.New(rs, nil).WithKeys(keys)
	write(t, la, "a.txt", "changed here")
	write(t, la, "b.txt", "new here")
	if _, err := a.Sync(a.pairs, nil); err != nil {
		t.Fatal(err)
	}
	c := e.cloud()
	if c["/internal/Notes/n.md"] != "note" || c[R+"/b.txt"] != "new here" || c[R+"/a.txt"] != "changed here" {
		t.Fatalf("cloud %v", c)
	}
	found := false
	for p, v := range c {
		if strings.Contains(p, "(conflict ") && v == "changed in orOS meanwhile" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the other device's edit was lost: %v", c)
	}
}

func TestTooBigStaysLocal(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.MaxFileSize = 10
	la := a.folder("docs", R)
	write(t, la, "big.bin", "more than ten bytes")
	write(t, la, "small", "ok")
	r := a.sync()
	if r.Uploaded != 1 || len(r.Folders["docs"].LocalOnly) != 1 {
		t.Fatalf("%+v %+v", r, r.Folders["docs"])
	}
}

func TestOtherVaultFilesArePreserved(t *testing.T) {
	e := newEnv(t)
	e.put("/internal/Notes/todo.md", "milk")
	e.put(DriveRoot+"/Laptop/Docs/x.txt", "other computer")
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	a.sync()
	os.Remove(filepath.Join(la, "a.txt"))
	a.sync()
	c := e.cloud()
	if len(c) != 2 || c["/internal/Notes/todo.md"] != "milk" || c[DriveRoot+"/Laptop/Docs/x.txt"] != "other computer" {
		t.Fatalf("cloud %v", c)
	}
}

func TestNamesWindowsCannotHoldAreSkipped(t *testing.T) {
	old := goos
	goos = "windows"
	defer func() { goos = old }()
	e := newEnv(t)
	e.put(R+"/a:b.txt", "colon")
	e.put(R+"/Same.txt", "1")
	e.put(R+"/same.txt", "2")
	a := e.device("a")
	la := a.folder("docs", R)
	r := a.sync()
	fs := files(t, la)
	if len(fs) != 1 || fs[0] != "Same.txt" {
		t.Fatalf("files %v", fs)
	}
	if len(r.Folders["docs"].Skipped) != 2 || len(e.cloud()) != 3 {
		t.Fatalf("%+v", r.Folders["docs"])
	}
	a.sync()
	if len(e.cloud()) != 3 {
		t.Fatal("skipped cloud files were deleted")
	}
}

func TestUnreadableFolderIsNotADeletion(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "locked/a.txt", "a")
	a.sync()
	os.Chmod(filepath.Join(la, "locked"), 0)
	defer os.Chmod(filepath.Join(la, "locked"), 0o755)
	if r := a.sync(); r.DeletedRemote != 0 {
		t.Fatalf("%+v", r)
	}
	if len(e.cloud()) != 1 {
		t.Fatal("deleted")
	}
}

func TestLocalChangeDuringPassWins(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "a.txt", "v1")
	a.sync()
	e.put(R+"/a.txt", "from orOS")
	// The user saves between the scan and the download.
	r, _ := e.browser().FetchManifest()
	ent := r.Files[R+"/a.txt"]
	lf := &localFile{Size: 2, MTime: 0}
	if err := a.download(&OSFolder{Root: la}, &State{Files: map[string]*Record{}}, "a.txt", ent, lf); err != errChanged {
		t.Fatalf("expected errChanged, got %v", err)
	}
	if got, _ := read(t, la, "a.txt"); got != "v1" {
		t.Fatal(got)
	}
}

func TestDecideTable(t *testing.T) {
	cases := []struct {
		b, l, r string
		want    Action
	}{
		{"", "", "", Same}, {"x", "x", "x", Same}, {"", "a", "a", Same}, {"x", "", "", Same},
		{"x", "x", "y", Download}, {"x", "x", "", DeleteLocal},
		{"x", "y", "x", Upload}, {"x", "", "x", DeleteRemote},
		{"x", "", "y", Download}, {"x", "y", "", Upload},
		{"x", "y", "z", Conflict}, {"", "a", "b", Conflict},
		{"", "a", "", Upload}, {"", "", "b", Download},
	}
	for _, c := range cases {
		if got := decide(c.b, c.l, c.r); got != c.want {
			t.Errorf("decide(%q,%q,%q) = %v, want %v", c.b, c.l, c.r, got, c.want)
		}
	}
}

func TestConflictNameMatchesVaultJS(t *testing.T) {
	ts := time.Date(2026, 10, 16, 9, 5, 7, 0, time.Local)
	if got := ConflictName("a/plan.md", ts, 0); got != "a/plan (conflict 20261016-090507).md" {
		t.Fatal(got)
	}
	if got := ConflictName(".bashrc", ts, 2); got != ".bashrc (conflict 20261016-090507-2)" {
		t.Fatal(got)
	}
}

// A different cloud (Dropbox to WebDAV, another server) is a first
// sync: files synced with the old cloud and missing in the new one
// are uploaded, never deleted.
func TestCloudChangeNeverDeletes(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "x.txt", "x")
	write(t, la, "y.txt", "y")
	a.sync()
	if changed, err := NoteCloud(a.StateDir, "dropbox"); changed || err != nil {
		t.Fatal("same cloud read as a change", err)
	}

	other := newEnv(t)
	other.put(R+"/y.txt", "y")
	a.Vault = vault.New(other.store, nil).WithKeys(keys)
	if changed, err := NoteCloud(a.StateDir, "webdav:chris@https://cloud.example.com/remote.php/dav/files/chris/orOS"); !changed || err != nil {
		t.Fatal("new cloud not noticed", err)
	}
	r := a.sync()
	if r.DeletedLocal+r.DeletedRemote != 0 || r.Uploaded != 1 {
		t.Fatalf("%+v", r)
	}
	if _, ok := read(t, la, "x.txt"); !ok {
		t.Fatal("x.txt deleted")
	}
	if c := other.cloud(); c[R+"/x.txt"] != "x" || c[R+"/y.txt"] != "y" {
		t.Fatalf("cloud %v", c)
	}
	if changed, _ := NoteCloud(a.StateDir, "webdav:chris@https://cloud.example.com/remote.php/dav/files/chris/orOS"); changed {
		t.Fatal("noticed twice")
	}
}

// The app shows "uploading X of Y" from Progress: totals first, then one
// call per file, ending at the totals; an idle pass says nothing.
func TestProgressCountsUploads(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "one.txt", "12345")
	write(t, la, "two.txt", "123")
	lb := a.folder("pics", DriveRoot+"/PC/Pics")
	write(t, lb, "p.jpg", "1234567")
	var got []Progress
	a.Progress = func(p Progress) { got = append(got, p) }
	if r := a.sync(); r.Uploaded != 3 {
		t.Fatalf("uploaded %d", r.Uploaded)
	}
	if len(got) != 4 {
		t.Fatalf("calls %+v", got)
	}
	first, last := got[0], got[3]
	if first.Files != 3 || first.Bytes != 15 || first.FilesDone != 0 ||
		last.FilesDone != 3 || last.BytesDone != 15 {
		t.Fatalf("progress %+v", got)
	}
	// Per folder, for the page's folder list.
	if f := first.Folders["docs"]; f != (FolderProgress{Files: 2, Bytes: 8}) {
		t.Fatalf("docs at start %+v", f)
	}
	if f := last.Folders["pics"]; f != (FolderProgress{Files: 1, FilesDone: 1, Bytes: 7, BytesDone: 7}) {
		t.Fatalf("pics at end %+v", f)
	}
	got[0].Folders["docs"] = FolderProgress{} // each call has its own copy
	if got[1].Folders["docs"].Files != 2 {
		t.Fatal("calls share one map")
	}
	got = nil
	a.sync()
	if len(got) != 0 {
		t.Fatalf("idle pass %+v", got)
	}
}

// UP-NOW: a small file rewritten again and again (REAPER rewrites its
// .oros-lock every 60 s) changed between the scan and the upload on
// every pass, so it never reached the cloud. The content as it stands
// at upload time goes up when it is whole and rested; one still being
// written waits for the next pass, and a conflict copy must still be
// what the engine wrote.
func TestFileRewrittenBeforeItsUploadStillGoesUp(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("music", R)
	write(t, la, "song.rpp.oros-lock", "pid 1 t 1")
	p := filepath.Join(la, "song.rpp.oros-lock")
	rewrite := func(text string, at time.Time) {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	once := false
	a.Progress = func(Progress) {
		if !once {
			once = true
			rewrite("pid 1 t 2 (rewritten)", time.Now().Add(-time.Minute))
		}
	}
	r := a.sync()
	if r.Uploaded != 1 || r.Busy {
		t.Fatalf("%+v", r)
	}
	if got := e.cloud()[R+"/song.rpp.oros-lock"]; got != "pid 1 t 2 (rewritten)" {
		t.Fatalf("cloud has %q", got)
	}
	// The record is the content that went up: the next pass is quiet.
	a.Progress = nil
	if r := a.sync(); r.Uploaded != 0 || r.Busy {
		t.Fatalf("second pass %+v", r)
	}

	// Rewritten just now (still being written): it waits, nothing goes up.
	write(t, la, "song.rpp.oros-lock", "pid 1 t 3")
	once = false
	a.Opt.StableAfter = time.Hour
	a.Progress = func(Progress) {
		if !once {
			once = true
			rewrite("pid 1 t 4", time.Now())
		}
	}
	// The scan itself must see the t 3 write as rested.
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(p, old, old)
	r = a.sync()
	if r.Uploaded != 0 || !r.Busy {
		t.Fatalf("fresh rewrite %+v", r)
	}
	if got := e.cloud()[R+"/song.rpp.oros-lock"]; got != "pid 1 t 2 (rewritten)" {
		t.Fatalf("cloud has %q", got)
	}
}

// CHURN-1: a file this engine sent up less than ChurnEvery ago and that
// changed again waits for the rest of it, so a lock rewritten every
// minute writes the manifest at most every ChurnEvery; a new file and a
// deletion go at once.
func TestFileThatKeepsChangingWaitsItsTurn(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	now := time.Now()
	a.Now = func() time.Time { return now }
	a.Opt.ChurnEvery = 2 * time.Minute
	la := a.folder("music", R)
	write(t, la, "song.rpp.oros-lock", "beat 1")
	if r := a.sync(); r.Uploaded != 1 || r.Later != 0 {
		t.Fatalf("first %+v", r)
	}
	now = now.Add(time.Minute)
	write(t, la, "song.rpp.oros-lock", "beat 2")
	write(t, la, "song.rpp", "a real new file")
	big := strings.Repeat("x", 70<<10)
	write(t, la, "big.rpp", big)
	r := a.sync()
	if r.Uploaded != 2 || r.Later != time.Minute {
		t.Fatalf("second %+v", r)
	}
	// A bigger file (a saved .rpp) that changes again goes at once.
	now = now.Add(time.Second)
	write(t, la, "big.rpp", big+"y")
	if r := a.sync(); r.Uploaded != 1 || e.cloud()[R+"/big.rpp"] != big+"y" {
		t.Fatalf("big %+v", r)
	}
	c := e.cloud()
	if c[R+"/song.rpp.oros-lock"] != "beat 1" || c[R+"/song.rpp"] != "a real new file" {
		t.Fatalf("cloud %v", c)
	}
	now = now.Add(time.Minute)
	if r := a.sync(); r.Uploaded != 1 || r.Later != 0 {
		t.Fatalf("third %+v", r)
	}
	if got := e.cloud()[R+"/song.rpp.oros-lock"]; got != "beat 2" {
		t.Fatalf("lock %q", got)
	}
	// REAPER closes: the lock goes at once, however recent its upload.
	now = now.Add(time.Second)
	os.Remove(filepath.Join(la, "song.rpp.oros-lock"))
	if r := a.sync(); r.DeletedRemote != 1 {
		t.Fatalf("delete %+v", r)
	}
	if _, ok := e.cloud()[R+"/song.rpp.oros-lock"]; ok {
		t.Fatal("lock still in the cloud")
	}
}

// After a refused manifest write the pass waits before it reads again,
// so the writer that won (orOS) can finish its own sync.
func TestConflictWaitsBeforeTheRerun(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	a.Opt.ConflictWait = 10 * time.Second
	var slept []time.Duration
	la := a.folder("docs", R)
	write(t, la, "a.txt", "a")
	raced := false
	a.Progress = func(Progress) {
		if !raced {
			raced = true
			e.put(R+"/other.txt", "from orOS") // another writer beats this pass
		}
	}
	a.Sleep = func(d time.Duration) { slept = append(slept, d) }
	r := a.sync()
	if r.Uploaded != 1 || len(slept) != 1 || slept[0] < 10*time.Second || slept[0] > 30*time.Second {
		t.Fatalf("%+v slept %v", r, slept)
	}
	c := e.cloud()
	if c[R+"/a.txt"] != "a" || c[R+"/other.txt"] != "from orOS" {
		t.Fatalf("cloud %v", c)
	}
}

// ORDER-1: deletions and the smallest files go first, across folders,
// and a pass stops sending after UploadFor (after a committed batch),
// so a long queue in Documents never holds back REAPER's lock in Music
// or the downloads that only the next pass reads.
func TestSmallFilesFirstAndLongQueuesYield(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	now := time.Now()
	a.Now = func() time.Time { now = now.Add(time.Minute); return now }
	a.Opt.BatchFiles = 2
	a.Opt.UploadFor = 3 * time.Minute
	docs := a.folder("docs", R+"/Documents")
	music := a.folder("music", R+"/Music")
	for i := 0; i < 10; i++ {
		write(t, docs, fmt.Sprintf("queue/%02d.bin", i), strings.Repeat("x", 1000+i))
	}
	write(t, music, "song.rpp.oros-lock", "beat")
	r := a.sync()
	if !r.Busy || r.Uploaded == 0 || r.Uploaded >= 11 {
		t.Fatalf("first pass %+v", r)
	}
	if _, ok := e.cloud()[R+"/Music/song.rpp.oros-lock"]; !ok {
		t.Fatal("the lock waited behind the queue")
	}
	// A file from orOS reaches this computer in the next pass, while the queue is still going.
	e.put(R+"/Documents/from-oros.txt", "hello")
	r = a.sync()
	if r.Downloaded != 1 {
		t.Fatalf("second pass %+v", r)
	}
	for i := 0; i < 10 && r.Busy; i++ {
		r = a.sync()
	}
	if r.Busy || len(e.cloud()) != 12 {
		t.Fatalf("queue not drained: %+v, %d in the cloud", r, len(e.cloud()))
	}
}

// DQ-1: orOS asks for a file of this computer first (vault/want.json,
// written by orOS only) and sees what the computer still has to send
// (the manifest's "queue", written only with the commits a pass makes
// anyway). An ask moves the file to the front and lets it skip the
// CHURN-1 wait; an old ask counts for nothing; other computers'
// entries stay as read.
func TestOrOSAsksAFileFirstAndSeesTheQueue(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	now := time.Now()
	a.Now = func() time.Time { now = now.Add(time.Minute); return now }
	a.Opt.BatchFiles = 2
	a.Opt.UploadFor = 3 * time.Minute
	docs := a.folder("docs", R)
	for i := 0; i < 10; i++ {
		write(t, docs, fmt.Sprintf("queue/%02d.bin", i), strings.Repeat("x", 1000+i))
	}
	write(t, docs, "book.pdf", strings.Repeat("y", 5000))
	write(t, docs, "old.pdf", strings.Repeat("z", 6000))
	want := func(ages map[string]time.Duration) {
		t.Helper()
		w := map[string]int64{}
		for p, age := range ages {
			w[p] = now.Add(-age).UnixMilli()
		}
		b, _ := json.Marshal(map[string]any{"ver": 1, "want": w})
		if _, err := e.store.Put(vault.WantKey, keys.Seal(b), vault.Overwrite); err != nil {
			t.Fatal(err)
		}
	}
	want(map[string]time.Duration{R + "/book.pdf": time.Minute, R + "/old.pdf": 2 * time.Hour})
	// Another computer's queue, as its own Drive wrote it.
	r0, err := e.browser().FetchManifest()
	if err != nil {
		t.Fatal(err)
	}
	r0.SetQueue("Laptop", vault.Queue{T: 1, N: 3, B: 30})
	if err := e.browser().Commit(r0); err != nil {
		t.Fatal(err)
	}

	var first *Progress
	a.Progress = func(p Progress) {
		if first == nil {
			first = &p
		}
	}
	r := a.sync()
	if !r.Busy {
		t.Fatalf("first pass %+v", r)
	}
	if first == nil || len(first.Next) == 0 || first.Next[0].Path != "book.pdf" || !first.Next[0].Wanted || first.Next[1].Path != "queue/00.bin" {
		t.Fatalf("first progress %+v", first)
	}
	if _, ok := e.cloud()[R+"/book.pdf"]; !ok {
		t.Fatal("the file orOS asked for waited behind the queue")
	}
	if _, ok := e.cloud()[R+"/old.pdf"]; ok {
		t.Fatal("an ask two hours old moved a file up")
	}
	m, err := e.browser().FetchManifest()
	if err != nil {
		t.Fatal(err)
	}
	q, ok := m.QueueOf("PC")
	if !ok || q.N == 0 || q.T == 0 || q.N != len(q.Next) || q.Next[0].S > q.Next[len(q.Next)-1].S {
		t.Fatalf("queue %+v %v", q, ok)
	}
	var left int64
	for _, x := range q.Next {
		if _, up := e.cloud()[x.P]; up {
			t.Fatalf("%s is up and still listed", x.P)
		}
		left += x.S
	}
	if q.B != left || q.Next[len(q.Next)-1].P != R+"/old.pdf" {
		t.Fatalf("queue %+v", q)
	}
	if l, ok := m.QueueOf("Laptop"); !ok || l.N != 3 {
		t.Fatalf("the other computer's queue %+v", l)
	}
	for i := 0; i < 10 && r.Busy; i++ {
		r = a.sync()
	}
	m, _ = e.browser().FetchManifest()
	if q, ok := m.QueueOf("PC"); r.Busy || !ok || q.N != 0 || q.B != 0 || q.Next == nil || len(q.Next) != 0 {
		t.Fatalf("drained %+v: %+v", r, q)
	}

	// CHURN-1 holds a small file sent a moment ago; an ask lets it go.
	a.Opt.ChurnEvery = time.Hour
	write(t, docs, "queue/00.bin", "changed")
	if r := a.sync(); r.Uploaded != 0 || r.Later == 0 {
		t.Fatalf("churn %+v", r)
	}
	want(map[string]time.Duration{R + "/queue/00.bin": 0})
	if r := a.sync(); r.Uploaded != 1 || e.cloud()[R+"/queue/00.bin"] != "changed" {
		t.Fatalf("asked %+v", r)
	}
}

func TestWantsAreReadWithCare(t *testing.T) {
	now := time.Now()
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	plain, _ := json.Marshal(map[string]any{"ver": 1, "want": map[string]any{
		R + "/a.txt": ms(0), R + "/b.txt": ms(2 * time.Hour), R + "/c.txt": ms(-time.Hour),
		"/etc/passwd": ms(0), R + "/../x": ms(0), R + "/d.txt": "soon",
	}})
	got := vault.ParseWants(plain, now)
	if len(got) != 1 || !got[R+"/a.txt"] {
		t.Fatalf("wants %v", got)
	}
	if vault.ParseWants([]byte(`{"ver":2,"want":{}}`), now) != nil || vault.ParseWants([]byte(`nope`), now) != nil {
		t.Fatal("an unknown list counted")
	}
	if d := vault.DeviceOf(R + "/x.txt"); d != "PC" {
		t.Fatalf("device %q", d)
	}
	if d := vault.DeviceOf("/internal/Docs/x"); d != "" {
		t.Fatalf("device %q", d)
	}
}

// LIB-1 (Chris 2026-12-25): library files (.zim, offline maps, models,
// anything under a Kiwix folder) stay where they are unless the folder
// picks them; leaving them out deletes nothing on either side, also for a
// folder that synced them before.
func TestLibraryFilesStayWhereTheyAre(t *testing.T) {
	e := newEnv(t)
	a := e.device("a")
	la := a.folder("docs", R)
	write(t, la, "report.txt", "mine")
	write(t, la, "wikipedia_el.zim", "zim")
	write(t, la, "Kiwix/notes.txt", "kiwix's")
	write(t, la, "big.zimaa", "part")
	write(t, la, "maps/greece.pmtiles", "tiles")
	r := a.sync()
	if r.Uploaded != 1 {
		t.Fatalf("uploaded %d, want only report.txt", r.Uploaded)
	}
	c := e.cloud()
	if len(c) != 1 || c[R+"/report.txt"] != "mine" {
		t.Fatalf("cloud %v", c)
	}
	if got := r.Folders["docs"].LibraryOnly; len(got) != 4 {
		t.Fatalf("library list %v", got)
	}
	// A library file another device put in orOS is not downloaded and not deleted.
	e.put(R+"/from-elsewhere.zim", "theirs")
	if r := a.sync(); r.Downloaded+r.DeletedRemote+r.DeletedLocal != 0 {
		t.Fatalf("%+v", r)
	}
	if _, ok := read(t, la, "from-elsewhere.zim"); ok {
		t.Fatal("a library file came down")
	}
	if e.cloud()[R+"/from-elsewhere.zim"] != "theirs" {
		t.Fatal("a library file in orOS was deleted")
	}

	// A folder that picked libraries sends them; leaving them out again
	// deletes nothing, also when they are then deleted on one side.
	a.pairs[0].Libraries = true
	if r := a.sync(); r.Uploaded != 4 || r.Downloaded != 1 {
		t.Fatalf("with libraries: %+v", r)
	}
	a.pairs[0].Libraries = false
	if r := a.sync(); r.Uploaded+r.Downloaded+r.DeletedRemote+r.DeletedLocal != 0 {
		t.Fatalf("libraries left out again: %+v", r)
	}
	os.Remove(filepath.Join(la, "wikipedia_el.zim"))
	e.del(R + "/maps/greece.pmtiles")
	if r := a.sync(); r.DeletedRemote+r.DeletedLocal != 0 || r.Folders["docs"].HeldDeletes != 0 {
		t.Fatalf("a deletion crossed over: %+v", r)
	}
	if e.cloud()[R+"/wikipedia_el.zim"] != "zim" {
		t.Fatal("the cloud copy of a library file was deleted")
	}
	if got, _ := read(t, la, "maps/greece.pmtiles"); got != "tiles" {
		t.Fatal("the local copy of a library file was deleted")
	}
	for rel, want := range map[string]bool{"a.zim": true, "A/B.ZIM": true, "x.zimab": true, "kiwix/a.txt": true,
		"oros-library/maps/x": true, "m.gguf": true, "osm/greece.osm.pbf": true, "zim.txt": false, "kiwix.txt": false, "Documents/report.pdf": false} {
		if LibraryRel(rel) != want {
			t.Errorf("LibraryRel(%q) = %v", rel, !want)
		}
	}
}
