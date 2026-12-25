//go:build linux && !android

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// The setting mounts the disk while unlocked and unmounts it on lock.
func TestMountFollowsTheSettingAndTheLock(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("no /dev/fuse")
	}
	s, dir := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	v := vault.New(s.Store, vault.NewPassphrase(pass))
	if err := v.PutFiles(map[string]vault.File{"/internal/Docs/hello.txt": {Data: []byte("hello")}}, nil); err != nil {
		t.Fatal(err)
	}
	mnt := filepath.Join(dir, "orOS")
	rel := "relative"
	if err := s.SetPrefs(Prefs{Mount: &rel}); err == nil {
		t.Fatal("a relative path was accepted")
	}
	if err := s.SetPrefs(Prefs{Mount: &mnt}); err != nil {
		t.Fatal(err)
	}
	s.syncMount()
	defer s.unmount()
	st := s.Status().Mount
	if !st.Mounted {
		t.Skipf("cannot mount here: %s", st.Error)
	}
	if b, err := os.ReadFile(filepath.Join(mnt, "Docs/hello.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("%q %v", b, err)
	}
	if err := s.Lock(); err != nil {
		t.Fatal(err)
	}
	s.syncMount()
	if s.Status().Mount.Mounted {
		t.Fatal("still mounted after lock")
	}
	if ents, _ := os.ReadDir(mnt); len(ents) != 0 {
		t.Fatal("the folder still shows the disk")
	}
	// A folder with files in it is never mounted over.
	off := ""
	s.SetPrefs(Prefs{Mount: &off})
	full := filepath.Join(dir, "full")
	os.MkdirAll(full, 0o755)
	os.WriteFile(filepath.Join(full, "mine.txt"), []byte("x"), 0o644)
	if err := s.Unlock(pass, false); err != nil {
		t.Fatal(err)
	}
	s.SetPrefs(Prefs{Mount: &full})
	s.syncMount()
	if m := s.Status().Mount; m.Mounted || m.Error == "" {
		t.Fatalf("%+v", m)
	}
}

// HIDE-OWN on Linux: ~/orOS does not show this computer's own
// Drive/<device> folder, whose files are on the computer already.
func TestMountHidesTheComputersOwnFolder(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("no /dev/fuse")
	}
	s, dir := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	v := vault.New(s.Store, vault.NewPassphrase(pass))
	if err := v.PutFiles(map[string]vault.File{
		"/internal/Drive/orOS USB 1a2b/mine.txt": {Data: []byte("mine")},
		"/internal/Drive/Laptop/theirs.txt":      {Data: []byte("theirs")},
	}, nil); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.settings.Device = "orOS USB 1a2b"
	s.mu.Unlock()
	mnt := filepath.Join(dir, "orOS")
	if err := s.SetPrefs(Prefs{Mount: &mnt}); err != nil {
		t.Fatal(err)
	}
	s.syncMount()
	defer s.unmount()
	if st := s.Status().Mount; !st.Mounted {
		t.Skipf("cannot mount here: %s", st.Error)
	}
	ents, err := os.ReadDir(filepath.Join(mnt, "Drive"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 || ents[0].Name() != "Laptop" {
		t.Fatalf("%v", ents)
	}
	// The computer is renamed: the new own folder hides at once.
	s.mu.Lock()
	s.settings.Device = "Laptop"
	s.mu.Unlock()
	s.syncMount()
	time.Sleep(1100 * time.Millisecond) // the kernel keeps entries for a second
	ents, _ = os.ReadDir(filepath.Join(mnt, "Drive"))
	if len(ents) != 1 || ents[0].Name() != "orOS USB 1a2b" {
		t.Fatalf("%v", ents)
	}
}

// MOUNT-ON (USB beta.20 laptop test): signed in and unlocked, the disk is
// shown at ~/orOS without a click; a person who turned it off keeps it off.
func TestMountIsOnByDefault(t *testing.T) {
	s, dir := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	s.syncMount()
	defer s.unmount()
	if got := s.Status().Settings.Mount; got != filepath.Join(dir, "orOS") {
		t.Fatalf("mount setting %q", got)
	}
	off := ""
	if err := s.SetPrefs(Prefs{Mount: &off}); err != nil {
		t.Fatal(err)
	}
	s.syncMount()
	if got := s.Status().Settings.Mount; got != "" {
		t.Fatalf("turned off, came back as %q", got)
	}
}
