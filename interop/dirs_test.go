package interop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vdisk"
)

// VD-DIR: empty folders travel between the real vault.js and the Go
// disk in both directions, and so does their deletion.
func TestEmptyFoldersBothWays(t *testing.T) {
	e := setup(t)
	if src, err := os.ReadFile(filepath.Join(e.src, "vault.js")); err != nil || !bytes.Contains(src, []byte("dirChanged")) {
		t.Skip("this orOS does not sync folders yet (VD-DIR)")
	}
	writeDisk(t, e.disk, map[string][]byte{"a.txt": []byte("a")})
	// Made in orOS (the browser), empty.
	if err := os.MkdirAll(filepath.Join(e.disk, "Mockups", "Claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.jsSync(false)
	d := &vdisk.Disk{Vault: goVault(e), CacheDir: filepath.Join(t.TempDir(), "cache"), TTL: time.Nanosecond}
	if i, err := d.Stat("Mockups/Claude"); err != nil || !i.Dir {
		t.Fatal("orOS's empty folder is not on the Go disk", i, err)
	}
	// Made on the computer (the Go disk), empty.
	if err := d.Mkdir("Τεστ από desktop"); err != nil {
		t.Fatal(err)
	}
	e.jsSync(false)
	if fi, err := os.Stat(filepath.Join(e.disk, "Τεστ από desktop")); err != nil || !fi.IsDir() {
		t.Fatal("the computer's empty folder did not reach orOS", err)
	}
	// Deleted on the computer: gone in orOS too, files untouched.
	if err := d.Remove("Τεστ από desktop", false); err != nil {
		t.Fatal(err)
	}
	e.jsSync(false)
	if _, err := os.Stat(filepath.Join(e.disk, "Τεστ από desktop")); !os.IsNotExist(err) {
		t.Fatal("deleted on the computer but still in orOS", err)
	}
	if b, _ := os.ReadFile(filepath.Join(e.disk, "a.txt")); string(b) != "a" {
		t.Fatal("a file was touched")
	}
	// Deleted in orOS: gone on the Go disk.
	if err := os.RemoveAll(filepath.Join(e.disk, "Mockups")); err != nil {
		t.Fatal(err)
	}
	e.jsSync(true) // --touch: the browser looks at the whole disk, as after an rm
	if _, err := d.Stat("Mockups/Claude"); err == nil {
		t.Fatal("deleted in orOS but still on the Go disk")
	}
}
