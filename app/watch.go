package app

import (
	"path/filepath"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
)

// watcher turns file system notifications in the mirrored folders into
// one signal after things have been quiet for a moment. Where watching
// is not possible (too many folders for inotify's limit, a network
// disk), the 10-minute pass still catches every change.
//
// The platform part (startWatch) sends changed paths to raw. On Windows
// it holds one handle per mirrored folder and watches the whole tree
// through it (WATCH-1): a handle on every subfolder, as a per-folder
// watcher keeps, stops Explorer from deleting a folder that has
// subfolders ("Folder Access Denied").
type watcher struct {
	out  chan struct{}
	end  chan struct{}
	raw  chan string
	stop func()
}

const quiet = 2 * time.Second

// watchRoots lists the folders a watcher covers: none while everything
// is paused, otherwise every folder that is not paused.
func watchRoots(pairs []mirror.Pair, paused bool) []string {
	if paused {
		return nil
	}
	var roots []string
	for _, p := range pairs {
		if !p.Paused {
			roots = append(roots, p.Local)
		}
	}
	return roots
}

func newWatcher(roots []string) *watcher {
	wt := &watcher{out: make(chan struct{}, 1), end: make(chan struct{}), raw: make(chan string, 64)}
	if len(roots) == 0 {
		return wt
	}
	stop, err := startWatch(roots, wt.raw, wt.end)
	if err != nil {
		return wt
	}
	wt.stop = stop
	go wt.loop()
	return wt
}

// send hands one changed path to the loop; false once the watcher is
// closed.
func send(raw chan<- string, end <-chan struct{}, p string) bool {
	select {
	case raw <- p:
		return true
	case <-end:
		return false
	}
}

func (wt *watcher) loop() {
	var timer *time.Timer
	var fire <-chan time.Time
	for {
		select {
		case <-wt.end:
			return
		case p := <-wt.raw:
			if mirror.Ignored(filepath.Base(p)) {
				continue
			}
			if timer == nil {
				timer = time.NewTimer(quiet)
			} else {
				timer.Reset(quiet)
			}
			fire = timer.C
		case <-fire:
			fire = nil
			select {
			case wt.out <- struct{}{}:
			default:
			}
		}
	}
}

// Events delivers one signal per quiet period after changes.
func (wt *watcher) Events() <-chan struct{} { return wt.out }

// Close stops watching and lets go of every handle before it returns.
func (wt *watcher) Close() {
	select {
	case <-wt.end:
		return
	default:
		close(wt.end)
	}
	if wt.stop != nil {
		wt.stop()
	}
}
