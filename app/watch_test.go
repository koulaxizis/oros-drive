package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
)

func waitSignal(t *testing.T, w *watcher, what string) {
	t.Helper()
	select {
	case <-w.Events():
	case <-time.After(15 * time.Second):
		t.Fatalf("no change signal after %s", what)
	}
}

// WATCH-1: watching a mirrored folder holds nothing open inside it, so
// a folder with subfolders can be deleted at once (on Windows a handle
// on each subfolder made Explorer answer "Folder Access Denied"), and
// changes deep in the tree, the deletion included, still start a pass.
func TestWatcherLetsFoldersWithSubfoldersGo(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "GitHub", "repo", "src", "pkg")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	w := newWatcher([]string{root})
	defer w.Close()
	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(deep, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, w, "a write four folders down")

	// Explorer's Delete moves the folder to the Recycle Bin, a rename:
	// with a handle on any subfolder Windows answers "Access is denied".
	moved := filepath.Join(root, "Moved")
	if err := os.Rename(filepath.Join(root, "GitHub"), moved); err != nil {
		t.Fatalf("moving a folder with subfolders while watched: %v", err)
	}
	waitSignal(t, w, "the move")
	if err := os.RemoveAll(moved); err != nil {
		t.Fatalf("deleting a folder with subfolders while watched: %v", err)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there after its deletion (held open?): %v", err)
	}
	waitSignal(t, w, "the deletion")

	// A folder made after the watch started is covered too.
	nd := filepath.Join(root, "New", "Inner")
	if err := os.MkdirAll(nd, 0o755); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, w, "a new folder")
	time.Sleep(500 * time.Millisecond)
	select { // drain a late signal
	case <-w.Events():
	default:
	}
	if err := os.WriteFile(filepath.Join(nd, "b.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSignal(t, w, "a write in the new folder")
}

// Close lets go of the folder: it can be removed right after.
func TestWatcherCloseLetsGo(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "Desktop")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := newWatcher([]string{root})
	time.Sleep(100 * time.Millisecond)
	done := make(chan struct{})
	go func() { w.Close(); w.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("removing the folder after Close: %v", err)
	}
}

func TestWatchRootsSkipPaused(t *testing.T) {
	pairs := []mirror.Pair{{ID: "a", Local: "A"}, {ID: "b", Local: "B", Paused: true}, {ID: "c", Local: "C"}}
	if got := watchRoots(pairs, false); !reflect.DeepEqual(got, []string{"A", "C"}) {
		t.Fatalf("roots = %v", got)
	}
	if got := watchRoots(pairs, true); len(got) != 0 {
		t.Fatalf("everything paused, yet roots = %v", got)
	}
	w := newWatcher(nil)
	w.Close() // nothing to watch: no backend, Close still fine
}
