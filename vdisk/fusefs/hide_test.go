//go:build linux

package fusefs

import (
	"os"
	"path/filepath"
	"testing"
)

// HIDE-OWN on Linux: the computer's own folders (here Docs/sub, as
// Drive/<device> would be) are not shown, and nothing reaches them
// through the folder; the files stay in orOS. Showing them again (a
// folder let go) needs no new mount.
func TestOwnFoldersAreNotShown(t *testing.T) {
	dir, _, v := mount(t, "Docs/sub")

	ents, err := os.ReadDir(filepath.Join(dir, "Docs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.Name() == "sub" {
			t.Fatal("the hidden folder is listed")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Docs/sub/b.txt")); !os.IsNotExist(err) {
		t.Fatalf("a hidden file is reachable: %v", err)
	}
	// Nothing is made there, and the folder above it does not move
	// (it would carry the hidden folder along).
	if err := os.Mkdir(filepath.Join(dir, "Docs/sub"), 0o755); err == nil {
		t.Fatal("made a hidden folder")
	}
	if err := os.WriteFile(filepath.Join(dir, "Docs/sub/c.txt"), []byte("x"), 0o644); err == nil {
		t.Fatal("wrote into a hidden folder")
	}
	if err := os.Rename(filepath.Join(dir, "Docs/a.txt"), filepath.Join(dir, "Docs/sub")); err == nil {
		t.Fatal("moved a file onto a hidden name")
	}
	if err := os.Rename(filepath.Join(dir, "Docs"), filepath.Join(dir, "Papers")); err == nil {
		t.Fatal("moved the folder that holds a hidden one")
	}
	if err := os.RemoveAll(filepath.Join(dir, "Docs")); err == nil {
		t.Fatal("removed the folder that holds a hidden one")
	}
	if got, ok := content(t, v, "/internal/Docs/sub/b.txt"); !ok || got != "beta" {
		t.Fatalf("the hidden file changed in orOS: %q %v", got, ok)
	}
	// The rest of the folder works as before.
	if b, err := os.ReadFile(filepath.Join(dir, "Docs/a.txt")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	} else if err == nil && string(b) != "alpha" {
		t.Fatalf("%q", b)
	}
}

func TestHideSet(t *testing.T) {
	h := &Hide{}
	h.Set("Drive/PC", "", "/", "/internal", "../x")
	for p, want := range map[string]bool{
		"/internal/Drive/PC":       true,
		"/internal/Drive/PC/a.txt": true,
		"/internal/Drive/PC2":      false,
		"/internal/Drive":          false,
		"/internal":                false,
	} {
		if h.Hidden(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
	if !h.holds("/internal/Drive") || h.holds("/internal/Drive/PC") {
		t.Error("holds")
	}
	h.Set()
	if h.Hidden("/internal/Drive/PC") {
		t.Error("still hidden after Set()")
	}
}
