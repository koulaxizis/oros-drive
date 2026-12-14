package app

import (
	"errors"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
	"github.com/koulaxizis/oros-drive/vdisk"
)

// Offline folders of the Linux folder (PIN-L, orOS USB Drive study ΔΔ,
// Chris 2026-12-14): the person marks folders of ~/orOS "available
// without internet"; every file in them is downloaded (vdisk pins,
// hash-checked, never pruned) in the background, and at least
// offlineFree bytes stay free on the disk (a stick fills up fast).
// Windows has the same through Explorer's own pins and the full copy
// (KEEP-1), Android through the app's offline files.

// offlineFree is the free space offline files never take (as KEEP-1).
const offlineFree = 5 << 30

// offlineEvery is how often the offline folders are brought up to date.
const offlineEvery = 10 * time.Minute

func offlineKeepFree() int64 {
	if offlineSupported {
		return offlineFree
	}
	return 0
}

// offlineSupported: the folders can be kept offline here (the Linux
// folder; the same platforms as the outbox).
const offlineSupported = diskWriteBack

type pinRun struct {
	running atomic.Bool
	mu      sync.Mutex
	last    time.Time
	st      *vdisk.PinStatus
}

// ErrNoOffline: this system keeps folders offline its own way.
var ErrNoOffline = errors.New("offline folders are kept by the system here")

// OfflineFolder is a folder the settings page offers to keep offline.
type OfflineFolder struct {
	Path   string `json:"path"` // as the person sees it, "Docs/Work"
	Pinned bool   `json:"pinned"`
}

// OfflineFolders lists the disk's folders (the top level and each
// computer's folder under Drive, the computer's own left out: its
// files are here already) and every pin, marked.
func (s *Service) OfflineFolders() ([]OfflineFolder, error) {
	if !offlineSupported {
		return nil, ErrNoOffline
	}
	d, err := s.Disk()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	hide := ownFolders(*s.settings)
	s.mu.Unlock()
	own := func(p string) bool {
		for _, k := range hide {
			if p == k || strings.HasPrefix(p, k+"/") {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	var out []OfflineFolder
	add := func(p string) {
		if p != "" && !seen[p] && !own(p) {
			seen[p] = true
			out = append(out, OfflineFolder{Path: p})
		}
	}
	top, err := d.List(vdisk.Root)
	if err != nil {
		return nil, err
	}
	for _, i := range top {
		if !i.Dir {
			continue
		}
		add(i.Name)
		if i.Name == "Drive" {
			sub, _ := d.List(vdisk.Root + "/Drive")
			for _, j := range sub {
				if j.Dir {
					add("Drive/" + j.Name)
				}
			}
		}
	}
	pins := map[string]bool{}
	for _, p := range d.Pins() {
		u := strings.TrimPrefix(strings.TrimPrefix(p, vault.RootPath), "/")
		pins[u] = true
		if !seen[u] && u != "" {
			seen[u] = true
			out = append(out, OfflineFolder{Path: u})
		}
	}
	for i := range out {
		out[i].Pinned = pins[out[i].Path]
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out, nil
}

// SetOffline keeps a folder of the disk offline (on) or lets it go back
// to the ordinary cache (off; nothing is deleted). Files start coming
// at once, in the background.
func (s *Service) SetOffline(p string, on bool) error {
	if !offlineSupported {
		return ErrNoOffline
	}
	p = strings.Trim(path.Clean("/"+p), "/")
	if p == "" || p == "." {
		return errors.New("choose a folder, not the whole disk")
	}
	d, err := s.Disk()
	if err != nil {
		return err
	}
	if err := d.SetPin(p, on); err != nil {
		return err
	}
	if on {
		s.pinsRun.mu.Lock()
		s.pinsRun.last = time.Time{}
		s.pinsRun.mu.Unlock()
		s.syncOffline(d)
	}
	return nil
}

// syncOffline brings the offline folders up to date in the background
// when the last pass is offlineEvery old (or a folder was just added);
// one pass at a time.
func (s *Service) syncOffline(d *vdisk.Disk) {
	if !offlineSupported || d == nil || len(d.Pins()) == 0 {
		return
	}
	r := &s.pinsRun
	r.mu.Lock()
	due := time.Since(r.last) >= offlineEvery
	r.mu.Unlock()
	if !due || !r.running.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer r.running.Store(false)
		st, err := d.SyncPins()
		if err != nil && st.Error == "" {
			st.Error = err.Error()
		}
		r.mu.Lock()
		r.last, r.st = time.Now(), &st
		if err != nil {
			r.last = time.Now().Add(-offlineEvery + time.Minute) // no network: again in a minute
		}
		r.mu.Unlock()
	}()
}

// offlineOf fills the offline part of the folder's state.
func (s *Service) offlineOf(m *MountInfo, d *vdisk.Disk) {
	if !offlineSupported || d == nil {
		return
	}
	m.PinsOK = true
	for _, p := range d.Pins() {
		m.Pins = append(m.Pins, strings.TrimPrefix(strings.TrimPrefix(p, vault.RootPath), "/"))
	}
	s.pinsRun.mu.Lock()
	if st := s.pinsRun.st; st != nil && len(m.Pins) > 0 {
		c := *st
		m.PinRun = &c
	}
	s.pinsRun.mu.Unlock()
}
