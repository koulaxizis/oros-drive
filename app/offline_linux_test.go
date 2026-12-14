//go:build linux && !android

package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// PIN-L: the settings page lists the disk's folders (not the
// computer's own Drive folder), a tick keeps one offline and its files
// download in the background.
func TestOfflineFoldersOnLinux(t *testing.T) {
	s, _ := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	v := vault.New(s.Store, vault.NewPassphrase(pass))
	if err := v.PutFiles(map[string]vault.File{
		"/internal/Docs/a.txt":           {Data: []byte("alpha")},
		"/internal/Drive/Stick/mine.txt": {Data: []byte("mine")},
		"/internal/Drive/Laptop/b.txt":   {Data: []byte("beta")},
		"/internal/top.txt":              {Data: []byte("file")},
	}, nil); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.settings.Device = "Stick"
	s.mu.Unlock()
	list, err := s.OfflineFolders()
	if err != nil {
		t.Fatal(err)
	}
	if want := []OfflineFolder{{Path: "Docs"}, {Path: "Drive"}, {Path: "Drive/Laptop"}}; !reflect.DeepEqual(list, want) {
		t.Fatalf("%+v", list)
	}
	if err := s.SetOffline("/", true); err == nil {
		t.Fatal("kept the whole disk offline")
	}
	if err := s.SetOffline("Drive/Laptop", true); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Disk()
	for i := 0; ; i++ {
		if st, _ := d.Stat("Drive/Laptop/b.txt"); st.Cached {
			break
		}
		if i > 100 {
			t.Fatal("the offline file did not come")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st, _ := d.Stat("Docs/a.txt"); st.Cached {
		t.Fatal("a folder not ticked came too")
	}
	list, _ = s.OfflineFolders()
	if !list[2].Pinned || list[0].Pinned {
		t.Fatalf("%+v", list)
	}
	if m := s.Status().Mount; !m.PinsOK || !reflect.DeepEqual(m.Pins, []string{"Drive/Laptop"}) {
		t.Fatalf("%+v", m)
	}
	if err := s.SetOffline("Drive/Laptop", false); err != nil || len(d.Pins()) != 0 {
		t.Fatal(err)
	}
}
