//go:build !windows

package app

import (
	"io/fs"
	"path/filepath"

	"github.com/fsnotify/fsnotify"

	"github.com/koulaxizis/oros-drive/mirror"
)

// startWatch watches every folder of each tree (inotify and kqueue have
// no recursive watch); a new folder is added as it appears.
func startWatch(roots []string, raw chan<- string, end <-chan struct{}) (func(), error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	for _, r := range roots {
		addTree(w, r)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-end:
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if mirror.Ignored(filepath.Base(ev.Name)) {
					continue
				}
				if ev.Op&fsnotify.Create != 0 {
					addTree(w, ev.Name) // a new folder: watch it too (a no-op for files)
				}
				if !send(raw, end, ev.Name) {
					return
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return func() { w.Close(); <-done }, nil
}

func addTree(w *fsnotify.Watcher, root string) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != root && mirror.Ignored(d.Name()) {
				return fs.SkipDir
			}
			if w.Add(p) != nil {
				return fs.SkipAll // out of watches: the periodic pass covers the rest
			}
		}
		return nil
	})
}
