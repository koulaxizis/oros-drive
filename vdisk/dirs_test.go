package vdisk

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// VD-DIR (orOS 2026-11-28): folders are listed in the manifest, empty
// ones too, with tombstones for deleted ones. These tests hold the
// promises: a folder made here reaches the other devices (and its
// parents), a deletion is a tombstone and removes it there, a rename
// moves it, the folder whose last file was deleted stays, a manifest
// without "dirs" (an older writer) keeps having none until a folder is
// made, and fields a newer orOS added survive every write.

// raw reads the cloud manifest's plaintext as JSON.
func (e *env) raw() map[string]json.RawMessage {
	e.t.Helper()
	buf, _, err := e.store.Get(vault.ManifestKey)
	if err != nil || buf == nil {
		e.t.Fatal("no manifest", err)
	}
	plain, err := keys.Open(buf)
	if err != nil {
		e.t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(plain, &m); err != nil {
		e.t.Fatal(err)
	}
	return m
}

// putRaw replaces the cloud manifest with doc (as another program would).
func (e *env) putRaw(doc map[string]any) {
	e.t.Helper()
	plain, _ := json.Marshal(doc)
	_, rev, err := e.store.Get(vault.ManifestKey)
	if err != nil {
		e.t.Fatal(err)
	}
	mode := vault.CreateOnly
	if rev != "" {
		mode = vault.UpdateRev(rev)
	}
	if _, err := e.store.Put(vault.ManifestKey, keys.Seal(plain), mode); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) dirs() map[string]vault.DirEntry {
	e.t.Helper()
	r, err := vault.New(e.store, nil).WithKeys(keys).FetchManifest()
	if err != nil {
		e.t.Fatal(err)
	}
	return r.Dirs
}

func TestMkdirReachesTheOtherDevicesAndSoDoesItsDeletion(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/a.txt": "a"})
	pc, phone := e.disk("pc"), e.disk("phone")
	if err := pc.Mkdir("Τεστ από desktop/Sub"); err != nil {
		t.Fatal(err)
	}
	d := e.dirs()
	if !d["/internal/Τεστ από desktop/Sub"].Live() || !d["/internal/Τεστ από desktop"].Live() {
		t.Fatal("not listed with its parent", d)
	}
	if len(pc.dirs) != 0 {
		t.Fatal("kept as a device-only folder", pc.dirs)
	}
	if l, err := phone.List("Τεστ από desktop"); err != nil || names(l) != "Sub/" {
		t.Fatal("the other device does not see it", names(l), err)
	}
	if err := phone.Mkdir("Τεστ από desktop/Sub"); !errors.Is(err, ErrExist) {
		t.Fatal("made twice", err)
	}
	if err := phone.Remove("Τεστ από desktop", false); !errors.Is(err, ErrNotEmpty) {
		t.Fatal("removed a folder with a folder in it without all", err)
	}
	if err := phone.Remove("Τεστ από desktop", true); err != nil {
		t.Fatal(err)
	}
	d = e.dirs()
	if d["/internal/Τεστ από desktop/Sub"].X != 1 || d["/internal/Τεστ από desktop"].X != 1 {
		t.Fatal("no tombstones", d)
	}
	if _, err := pc.Stat("Τεστ από desktop"); !errors.Is(err, ErrNotExist) {
		t.Fatal("still shown on the computer", err)
	}
	if e.content("/internal/a.txt") != "a" {
		t.Fatal("a file was touched")
	}
	tree, _, _ := pc.Tree(true)
	if _, ok := tree["/internal/Τεστ από desktop"]; ok {
		t.Fatal("a tombstone shows as a folder")
	}
}

func TestAFolderOrOSListedShowsHere(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/a.txt": "a"})
	e.putRaw(map[string]any{"ver": 2, "files": map[string]any{},
		"dirs": map[string]any{"/internal/Mockups/Claude": map[string]any{"m": "2026-11-28T20:00:00.000Z"},
			"/internal/Gone": map[string]any{"m": "2026-11-28T20:00:00.000Z", "x": 1}}})
	d := e.disk("pc")
	tree, _, err := d.Tree(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/internal/Mockups", "/internal/Mockups/Claude"} {
		if i, ok := tree[p]; !ok || !i.Dir {
			t.Fatal(p, "missing", tree)
		}
	}
	if _, ok := tree["/internal/Gone"]; ok {
		t.Fatal("a tombstone shows")
	}
	if _, err := d.Put("Mockups/Claude", write(t, "x"), ""); !errors.Is(err, ErrIsDir) {
		t.Fatal("a file over a listed folder", err)
	}
}

func TestRenameMovesListedFolders(t *testing.T) {
	e := newEnv(t)
	d := e.disk("pc")
	if err := d.Mkdir("Old/Inner"); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename("Old", "New"); err != nil {
		t.Fatal(err)
	}
	m := e.dirs()
	if !m["/internal/New/Inner"].Live() || !m["/internal/New"].Live() {
		t.Fatal("not at the new name", m)
	}
	if m["/internal/Old"].X != 1 || m["/internal/Old/Inner"].X != 1 {
		t.Fatal("old names not tombstoned", m)
	}
	if l, _ := e.disk("phone").List(""); names(l) != "New/" {
		t.Fatal(names(l))
	}
}

func TestTheFolderOfADeletedLastFileStays(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/Inv/2026/a.pdf": "pdf"})
	d := e.disk("pc")
	if err := d.Remove("Inv/2026/a.pdf", false); err != nil {
		t.Fatal(err)
	}
	if !e.dirs()["/internal/Inv/2026"].Live() {
		t.Fatal("the emptied folder is not listed", e.dirs())
	}
	if l, err := e.disk("phone").List("Inv/2026"); err != nil || len(l) != 0 {
		t.Fatal(names(l), err)
	}
}

func TestOlderManifestsStayAsTheyAreAndExtrasSurvive(t *testing.T) {
	e := newEnv(t)
	e.putRaw(map[string]any{"ver": 2, "files": map[string]any{}, "future": map[string]any{"k": 1}})
	d := e.disk("pc")
	if _, err := d.Put("a.txt", write(t, "a"), ""); err != nil {
		t.Fatal(err)
	}
	raw := e.raw()
	if string(raw["future"]) != `{"k":1}` {
		t.Fatal("extra lost", string(raw["future"]))
	}
	if _, ok := raw["dirs"]; ok {
		t.Fatal("a manifest without dirs got one from a plain file write")
	}
	if err := d.Mkdir("Box"); err != nil {
		t.Fatal(err)
	}
	raw = e.raw()
	if _, ok := raw["dirs"]; !ok || string(raw["future"]) != `{"k":1}` {
		t.Fatal("after mkdir", raw)
	}
}

func TestOldTombstonesAreDropped(t *testing.T) {
	e := newEnv(t)
	old := vault.ISO(time.Now().Add(-31 * 24 * time.Hour))
	fresh := vault.ISO(time.Now().Add(-time.Hour))
	e.putRaw(map[string]any{"ver": 2, "files": map[string]any{}, "dirs": map[string]any{
		"/internal/Old":   map[string]any{"m": old, "x": 1},
		"/internal/Fresh": map[string]any{"m": fresh, "x": 1},
		"/internal/Kept":  map[string]any{"m": old}}})
	if _, err := e.disk("pc").Put("a.txt", write(t, "a"), ""); err != nil {
		t.Fatal(err)
	}
	d := e.dirs()
	if _, ok := d["/internal/Old"]; ok {
		t.Fatal("an old tombstone stayed")
	}
	if d["/internal/Fresh"].X != 1 || !d["/internal/Kept"].Live() {
		t.Fatal(d)
	}
}
