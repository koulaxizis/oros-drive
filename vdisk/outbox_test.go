package vdisk

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// netStore is the cloud behind a network that can go away.
type netStore struct {
	*vault.DirStore
	down atomic.Bool
}

var errNoNetwork = errors.New("no network")

func (s *netStore) Get(k string) ([]byte, string, error) {
	if s.down.Load() {
		return nil, "", errNoNetwork
	}
	return s.DirStore.Get(k)
}

func (s *netStore) Put(k string, b []byte, m vault.PutMode) (string, error) {
	if s.down.Load() {
		return "", errNoNetwork
	}
	return s.DirStore.Put(k, b, m)
}

func (s *netStore) Rev(k string) (string, bool, error) {
	if s.down.Load() {
		return "", false, errNoNetwork
	}
	return s.DirStore.Rev(k)
}

func (s *netStore) Delete(k string) error {
	if s.down.Load() {
		return errNoNetwork
	}
	return s.DirStore.Delete(k)
}

func (s *netStore) List(p string) ([]string, error) {
	if s.down.Load() {
		return nil, errNoNetwork
	}
	return s.DirStore.List(p)
}

// wbDisk is a device with the Linux folder's write-back, behind net.
func (e *env) wbDisk(name string, net *netStore) *Disk {
	return &Disk{Vault: vault.New(net, nil).WithKeys(keys), CacheDir: filepath.Join(e.root, name),
		TTL: time.Nanosecond, WriteBack: true}
}

func conflictCopies(files map[string]vault.Entry) []string {
	var out []string
	for p := range files {
		if strings.Contains(p, "conflict") || strings.Contains(p, "σύγκρουση") {
			out = append(out, p)
		}
	}
	return out
}

func outboxFiles(t *testing.T, d *Disk) int {
	t.Helper()
	ents, _ := os.ReadDir(d.outboxDir())
	return len(ents)
}

// VD-WB: a save without the network is kept and shown as saved, lives
// through a restart, and goes up when the network is back, as the
// newest version and without a conflict copy of itself.
func TestSaveWithoutNetworkWaitsAndGoes(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/Docs/a.txt": "alpha"})
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("usb", net)
	st, err := d.Stat("Docs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	net.down.Store(true)

	i, err := d.Put("Docs/a.txt", write(t, "edited offline"), st.Hash)
	if err != nil || !i.Pending {
		t.Fatalf("offline save: %+v %v", i, err)
	}
	if _, err := d.Put("Docs/new/n.txt", write(t, "new offline"), ""); err != nil {
		t.Fatal(err)
	}
	if !d.Offline() {
		t.Fatal("not reported offline")
	}
	if st, err := d.Stat("Docs/a.txt"); err != nil || !st.Pending || st.Size != int64(len("edited offline")) {
		t.Fatalf("stat: %+v %v", st, err)
	}
	local, _, err := d.Fetch("Docs/a.txt")
	if b, _ := os.ReadFile(local); err != nil || string(b) != "edited offline" {
		t.Fatalf("read back %q %v", b, err)
	}
	list, err := d.List("Docs")
	if err != nil || names(list) != "new/ a.txt" {
		t.Fatalf("list %q %v", names(list), err)
	}
	if list, _ := d.List("Docs/new"); names(list) != "n.txt" {
		t.Fatalf("new folder %q", names(list))
	}
	net.down.Store(false)
	if e.content("/internal/Docs/a.txt") != "alpha" {
		t.Fatal("the cloud changed while offline")
	}

	// A restart before the network is back: the outbox is read again.
	d = e.wbDisk("usb", net)
	if st, err := d.Stat("Docs/new/n.txt"); err != nil || !st.Pending {
		t.Fatalf("after restart the waiting file is not shown: %+v %v", st, err)
	}
	if p := d.Pending(); len(p) != 2 {
		t.Fatalf("after restart: %+v", p)
	}
	sent, left, err := d.SendPending()
	if sent != 2 || left != 0 || err != nil {
		t.Fatalf("send: %d %d %v", sent, left, err)
	}
	if got := e.content("/internal/Docs/a.txt"); got != "edited offline" {
		t.Fatal(got)
	}
	if got := e.content("/internal/Docs/new/n.txt"); got != "new offline" {
		t.Fatal(got)
	}
	if c := conflictCopies(e.manifest()); len(c) != 0 {
		t.Fatalf("conflict copies of our own save: %v", c)
	}
	if n := outboxFiles(t, d); n != 0 {
		t.Fatalf("%d files left in the outbox", n)
	}
	// The writer that saved offline still holds the old base; its next
	// save continues from what landed, not as a conflict.
	if _, err := d.Put("Docs/a.txt", write(t, "edited again"), st.Hash); err != nil {
		t.Fatal(err)
	}
	if c := conflictCopies(e.manifest()); len(c) != 0 {
		t.Fatalf("conflict copy after the next save: %v", c)
	}
}

// FILES-V holds for the outbox: a file changed in orOS while ours
// waited keeps both versions.
func TestOfflineSaveKeepsTheOtherEdit(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/a.txt": "alpha"})
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("usb", net)
	st, _ := d.Stat("a.txt")
	net.down.Store(true)
	if _, err := d.Put("a.txt", write(t, "ours"), st.Hash); err != nil {
		t.Fatal(err)
	}
	// A newer save while still offline replaces the waiting one and
	// keeps the base it started from.
	if _, err := d.Put("a.txt", write(t, "ours, later"), ""); err != nil {
		t.Fatal(err)
	}
	if p := d.Pending(); len(p) != 1 {
		t.Fatalf("%+v", p)
	}
	net.down.Store(false)
	e.browser(map[string]string{"/internal/a.txt": "theirs"})
	if sent, _, err := d.SendPending(); sent != 1 || err != nil {
		t.Fatal(sent, err)
	}
	files := e.manifest()
	if got := e.content("/internal/a.txt"); got != "ours, later" {
		t.Fatal(got)
	}
	c := conflictCopies(files)
	if len(c) != 1 || e.content(c[0]) != "theirs" {
		t.Fatalf("their edit: %v", c)
	}
}

// Moving and deleting a waiting file happen on this device; nothing
// reaches the cloud that was not asked for.
func TestOutboxRenameAndRemove(t *testing.T) {
	e := newEnv(t)
	e.browser(map[string]string{"/internal/keep.txt": "k"})
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("usb", net)
	if _, err := d.Stat("keep.txt"); err != nil {
		t.Fatal(err)
	}
	net.down.Store(true)
	if _, err := d.Put("draft.txt", write(t, "draft"), ""); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename("draft.txt", "Notes/final.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Stat("draft.txt"); !errors.Is(err, ErrNotExist) {
		t.Fatal("old name still there", err)
	}
	if st, err := d.Stat("Notes/final.txt"); err != nil || !st.Pending {
		t.Fatalf("%+v %v", st, err)
	}
	if err := d.Remove("Notes", false); !errors.Is(err, ErrNotEmpty) {
		t.Fatal("a folder with a waiting file is not empty", err)
	}
	if _, err := d.Put("gone.txt", write(t, "x"), ""); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove("gone.txt", false); err != nil {
		t.Fatal(err)
	}
	net.down.Store(false)
	if sent, left, err := d.SendPending(); sent != 1 || left != 0 || err != nil {
		t.Fatal(sent, left, err)
	}
	files := e.manifest()
	if _, ok := files["/internal/Notes/final.txt"]; !ok {
		t.Fatal("renamed file did not go")
	}
	for _, p := range []string{"/internal/draft.txt", "/internal/gone.txt"} {
		if _, ok := files[p]; ok {
			t.Fatalf("%s reached the cloud", p)
		}
	}
	if _, ok := files["/internal/keep.txt"]; !ok {
		t.Fatal("keep.txt lost")
	}
}

// A file saved under another vault key (another orOS on this stick)
// never goes into this vault; it stays in the outbox.
func TestOutboxOfAnotherKeyStays(t *testing.T) {
	e := newEnv(t)
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("usb", net)
	if _, err := d.List(""); err != nil {
		t.Fatal(err)
	}
	net.down.Store(true)
	if _, err := d.Put("x.txt", write(t, "x"), ""); err != nil {
		t.Fatal(err)
	}
	net.down.Store(false)
	metas, _ := filepath.Glob(filepath.Join(d.outboxDir(), "*.json"))
	if len(metas) != 1 {
		t.Fatal(metas)
	}
	var pw pendingWrite
	b, _ := os.ReadFile(metas[0])
	json.Unmarshal(b, &pw)
	pw.Key = "another"
	b, _ = json.Marshal(&pw)
	os.WriteFile(metas[0], b, 0o600)
	d = e.wbDisk("usb", net)
	if sent, left, _ := d.SendPending(); sent != 0 || left != 1 {
		t.Fatal(sent, left)
	}
	if _, ok := e.manifest()["/internal/x.txt"]; ok {
		t.Fatal("went into another vault")
	}
}

// Without WriteBack (Windows, Android) nothing changes: a save without
// the network fails and nothing is queued.
func TestNoWriteBackFailsAsBefore(t *testing.T) {
	e := newEnv(t)
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("pc", net)
	d.WriteBack = false
	if _, err := d.List(""); err != nil {
		t.Fatal(err)
	}
	net.down.Store(true)
	if _, err := d.Put("x.txt", write(t, "x"), ""); err == nil {
		t.Fatal("saved without the network")
	}
	if _, err := d.Stat("x.txt"); err == nil {
		t.Fatal("shown without WriteBack")
	}
	if n := outboxFiles(t, d); n != 0 {
		t.Fatal("queued without WriteBack")
	}
}

// A name that cannot take the waiting file any more (a folder has it
// now) keeps it as a conflict copy beside it.
func TestOutboxNameTakenByAFolder(t *testing.T) {
	e := newEnv(t)
	net := &netStore{DirStore: e.store}
	d := e.wbDisk("usb", net)
	if _, err := d.List(""); err != nil {
		t.Fatal(err)
	}
	net.down.Store(true)
	if _, err := d.Put("Plan", write(t, "plan text"), ""); err != nil {
		t.Fatal(err)
	}
	net.down.Store(false)
	e.browser(map[string]string{"/internal/Plan/inside.txt": "i"})
	if sent, left, err := d.SendPending(); sent != 1 || left != 0 || err != nil {
		t.Fatal(sent, left, err)
	}
	c := conflictCopies(e.manifest())
	if len(c) != 1 || e.content(c[0]) != "plan text" {
		t.Fatalf("%v", c)
	}
}
