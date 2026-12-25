package interop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
	"github.com/koulaxizis/oros-drive/vault"
)

// The desktop mirror and the real orOS browser code edit the same
// mirrored folder, taking turns.

const driveDir = "Drive/PC/Έγγραφα"

type mirrorEnv struct {
	*env
	local string
	eng   *mirror.Engine
	pair  mirror.Pair
}

func setupMirror(t *testing.T) *mirrorEnv {
	e := setup(t)
	d := t.TempDir()
	m := &mirrorEnv{env: e, local: filepath.Join(d, "local")}
	os.MkdirAll(m.local, 0o755)
	// orOS starts the vault (key file + a note), as a real user would.
	writeDisk(t, e.disk, map[string][]byte{"Notes/todo.md": []byte("milk")})
	e.jsSync(true)
	v := goVault(e)
	if _, err := v.LoadKeys(false); err != nil {
		t.Fatal(err)
	}
	m.eng = &mirror.Engine{
		Vault:    v,
		StateDir: filepath.Join(d, "state"),
		Trash:    &mirror.DirTrash{Root: filepath.Join(d, "trash")},
		Opt:      mirror.Options{StableAfter: -1, ChurnEvery: -1, ConflictWait: -1, UploadFor: -1},
	}
	m.pair = mirror.Pair{ID: "docs", Local: m.local, Remote: vault.RootPath + "/" + driveDir}
	return m
}

func (m *mirrorEnv) pass() *mirror.Result {
	m.t.Helper()
	r, err := m.eng.Sync([]mirror.Pair{m.pair}, nil)
	if err != nil {
		m.t.Fatal(err)
	}
	return r
}

func (m *mirrorEnv) browser(touch bool) stats {
	args := []string{"sync", m.state, pass, "--fetch-drive"}
	if touch {
		args = append(args, "--touch")
	}
	return m.js(args...)
}

var tick = time.Now().Add(-time.Hour)

func (m *mirrorEnv) writeLocal(rel, text string) {
	p := filepath.Join(m.local, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(text), 0o644)
	tick = tick.Add(time.Second)
	os.Chtimes(p, tick, tick)
}

func (m *mirrorEnv) diskDrive() map[string][]byte {
	out := map[string][]byte{}
	for k, v := range readDisk(m.t, m.disk) {
		if strings.HasPrefix(k, driveDir+"/") {
			out[strings.TrimPrefix(k, driveDir+"/")] = v
		}
	}
	return out
}

func TestMirrorAndBrowserTakeTurns(t *testing.T) {
	m := setupMirror(t)
	files := map[string][]byte{}
	for k, v := range sample() {
		files[k] = v
		m.writeLocal(k, string(v))
	}
	if r := m.pass(); r.Uploaded != len(files) {
		t.Fatalf("mirror uploaded %d of %d", r.Uploaded, len(files))
	}
	// orOS sees the folder (fetching the on-demand files) and keeps the note.
	m.browser(false)
	sameFiles(t, m.diskDrive(), files)
	if string(readDisk(t, m.disk)["Notes/todo.md"]) != "milk" {
		t.Fatal("the note was lost")
	}

	// orOS edits one file, adds one, deletes one.
	writeDisk(t, filepath.Join(m.disk, driveDir), map[string][]byte{
		"a.txt":           []byte("edited in orOS"),
		"νέο/από-orOS.md": []byte("new"),
	})
	os.Remove(filepath.Join(m.disk, driveDir, "empty.txt"))
	if s := m.browser(true); s.Failed != 0 {
		t.Fatalf("browser: %+v", s)
	}
	r := m.pass()
	if r.Downloaded != 2 || r.DeletedLocal != 1 || r.Uploaded != 0 {
		t.Fatalf("mirror after orOS edits: %+v", r)
	}
	files["a.txt"] = []byte("edited in orOS")
	files["νέο/από-orOS.md"] = []byte("new")
	delete(files, "empty.txt")
	sameFiles(t, readDisk(t, m.local), files)

	// The computer edits; orOS picks it up; then both are quiet.
	m.writeLocal("Docs/Έγγραφα/σημείωση.md", "from the computer")
	if r := m.pass(); r.Uploaded != 1 {
		t.Fatalf("%+v", r)
	}
	m.browser(false)
	files["Docs/Έγγραφα/σημείωση.md"] = []byte("from the computer")
	sameFiles(t, m.diskDrive(), files)
	if s := m.browser(false); s.Uploaded+s.Downloaded != 0 {
		t.Fatalf("browser not quiet: %+v", s)
	}
	if r := m.pass(); r.Uploaded+r.Downloaded+r.DeletedLocal+r.DeletedRemote != 0 {
		t.Fatalf("mirror not quiet: %+v", r)
	}
}

func TestMirrorConflictWithBrowser(t *testing.T) {
	m := setupMirror(t)
	m.writeLocal("plan.md", "base")
	m.pass()
	m.browser(false)
	writeDisk(t, filepath.Join(m.disk, driveDir), map[string][]byte{"plan.md": []byte("orOS version")})
	m.browser(true)
	m.writeLocal("plan.md", "computer version")
	if r := m.pass(); r.Conflicts != 1 {
		t.Fatalf("%+v", r)
	}
	m.browser(false)
	got := m.diskDrive()
	if string(got["plan.md"]) != "computer version" || len(got) != 2 {
		t.Fatalf("orOS has %v", keys(got))
	}
	for k, v := range got {
		if k != "plan.md" && (!strings.HasPrefix(k, "plan (conflict ") || string(v) != "orOS version") {
			t.Fatalf("conflict copy %q = %q", k, v)
		}
	}
	sameFiles(t, readDisk(t, m.local), got)
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// DQ-1: the real orOS asks for a file first (vault/want.json); the
// mirror sends it ahead of the rest and writes what is left into the
// manifest, which the real orOS reads as this computer's queue.
func TestOrOSAsksFirstAndSeesTheQueue(t *testing.T) {
	m := setupMirror(t)
	if src, _ := os.ReadFile(filepath.Join(m.src, "vault.js")); !strings.Contains(string(src), "wantFirst") {
		t.Skip("this orOS has no DQ-1 yet (koulaxizis/oros PR #1603)")
	}
	for _, n := range []string{"a.txt", "b.txt", "c.txt", "wanted.txt"} {
		m.writeLocal(n, strings.Repeat("x", len(n)*10))
	}
	wanted := m.pair.Remote + "/wanted.txt"
	m.js("sync", m.state, pass, "--want="+wanted)
	if w := m.eng.Vault.Wants(time.Now()); !w[wanted] {
		t.Fatalf("Drive does not read orOS's ask: %v", w)
	}
	now := time.Now()
	m.eng.Now = func() time.Time { now = now.Add(time.Minute); return now }
	m.eng.Opt.BatchFiles, m.eng.Opt.UploadFor = 1, 2*time.Minute
	if r := m.pass(); !r.Busy {
		t.Fatalf("pass %+v", r)
	}
	out := filepath.Join(t.TempDir(), "queue.json")
	m.js("sync", m.state, pass, "--fetch-drive", "--queue-out="+out)
	if _, ok := m.diskDrive()["wanted.txt"]; !ok {
		t.Fatal("the file orOS asked for was not sent first")
	}
	raw, _ := os.ReadFile(out)
	var q []struct {
		Device string `json:"device"`
		Files  int    `json:"files"`
		Next   []struct {
			Path string `json:"path"`
		} `json:"next"`
	}
	if err := json.Unmarshal(raw, &q); err != nil || len(q) != 1 || q[0].Device != "PC" || q[0].Files == 0 || len(q[0].Next) != q[0].Files {
		t.Fatalf("orOS reads the queue as %s (%v)", raw, err)
	}
}

// DIR-M with the real vault.js: folders, empty ones too, and folder
// deletions travel both ways between a mirrored folder and orOS.
func TestMirrorFoldersWithBrowser(t *testing.T) {
	m := setupMirror(t)
	m.writeLocal("keep.txt", "k")
	os.MkdirAll(filepath.Join(m.local, "empty", "inner"), 0o755)
	m.pass()
	m.browser(false)
	isDir := func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
	if !isDir(filepath.Join(m.disk, driveDir, "empty", "inner")) {
		t.Fatal("empty folder made here did not reach orOS")
	}
	// orOS makes a folder.
	os.MkdirAll(filepath.Join(m.disk, driveDir, "from-orOS"), 0o755)
	m.browser(true)
	m.pass()
	if !isDir(filepath.Join(m.local, "from-orOS")) {
		t.Fatal("folder made in orOS not made here")
	}
	// Deleted here: gone in orOS.
	os.RemoveAll(filepath.Join(m.local, "empty"))
	m.pass()
	m.browser(false)
	if isDir(filepath.Join(m.disk, driveDir, "empty")) {
		t.Fatal("folder deleted here still in orOS")
	}
	// Deleted in orOS: gone here.
	os.RemoveAll(filepath.Join(m.disk, driveDir, "from-orOS"))
	m.browser(true)
	m.pass()
	if isDir(filepath.Join(m.local, "from-orOS")) {
		t.Fatal("folder deleted in orOS still here")
	}
	if _, err := os.Stat(filepath.Join(m.local, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	if r := m.pass(); r.Uploaded+r.Downloaded+r.DeletedLocal+r.DeletedRemote != 0 {
		t.Fatalf("mirror not quiet: %+v", r)
	}
}
