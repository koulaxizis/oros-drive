package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
)

// Probe (old watcher): can a folder with subfolders be deleted while watched?
func TestWatcherLetsFoldersWithSubfoldersGo(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "GitHub", "repo", "src", "pkg")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	w := newWatcher([]mirror.Pair{{ID: "x", Local: root}})
	defer w.Close()
	time.Sleep(200 * time.Millisecond)
	if err := os.RemoveAll(filepath.Join(root, "GitHub")); err != nil {
		t.Fatalf("deleting a folder with subfolders while watched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "GitHub")); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there after its deletion (held open?): %v", err)
	}
}
