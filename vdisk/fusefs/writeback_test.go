//go:build linux

package fusefs

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
	"github.com/koulaxizis/oros-drive/vdisk"
)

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

func (s *netStore) List(p string) ([]string, error) {
	if s.down.Load() {
		return nil, errNoNetwork
	}
	return s.DirStore.List(p)
}

// VD-WB through a real mount: a program saving into ~/orOS without
// the network sees the save succeed, reads its own file back, and the
// file reaches orOS when the network returns. Before, close(2) failed
// and the scratch copy was deleted.
func TestSaveInTheFolderWithoutNetwork(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("no /dev/fuse")
	}
	root := t.TempDir()
	dst := vault.NewDirStore(filepath.Join(root, "cloud"))
	keyDoc, keys, err := vault.NewKeyFile(vault.NewPassphrase(pass))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Put(vault.KeyFileKey, keyDoc, vault.CreateOnly); err != nil {
		t.Fatal(err)
	}
	v := vault.New(dst, vault.NewPassphrase(pass)).WithKeys(keys)
	if err := v.PutFiles(map[string]vault.File{"/internal/Docs/a.txt": {Data: []byte("alpha")}}, nil); err != nil {
		t.Fatal(err)
	}
	net := &netStore{DirStore: dst}
	d := &vdisk.Disk{Vault: vault.New(net, nil).WithKeys(keys), CacheDir: filepath.Join(root, "cache"),
		TTL: time.Nanosecond, WriteBack: true}
	dir := filepath.Join(root, "mnt")
	os.MkdirAll(dir, 0o755)
	srv, err := Mount(d, dir, nil)
	if err != nil {
		t.Skipf("cannot mount here: %v", err)
	}
	t.Cleanup(func() { srv.Unmount() })
	if _, err := os.ReadFile(filepath.Join(dir, "Docs", "a.txt")); err != nil {
		t.Fatal(err)
	}

	net.down.Store(true)
	time.Sleep(1100 * time.Millisecond) // past the kernel's attribute cache
	if err := os.WriteFile(filepath.Join(dir, "Docs", "a.txt"), []byte("saved on the train"), 0o644); err != nil {
		t.Fatalf("save without network failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Docs", "b.txt"), []byte("new on the train"), 0o644); err != nil {
		t.Fatalf("new file without network failed: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Docs", "a.txt")); err != nil || string(b) != "saved on the train" {
		t.Fatalf("read back %q %v", b, err)
	}
	if got, _ := content(t, v, "/internal/Docs/a.txt"); got != "alpha" {
		t.Fatal("cloud changed while offline")
	}
	net.down.Store(false)
	if sent, left, err := d.SendPending(); sent != 2 || left != 0 || err != nil {
		t.Fatal(sent, left, err)
	}
	for p, want := range map[string]string{"/internal/Docs/a.txt": "saved on the train", "/internal/Docs/b.txt": "new on the train"} {
		if got, ok := content(t, v, p); !ok || got != want {
			t.Fatalf("%s = %q", p, got)
		}
	}
}
