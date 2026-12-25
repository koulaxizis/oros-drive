//go:build linux && !android

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/hanwen/go-fuse/v2/fuse"

	"github.com/koulaxizis/oros-drive/mirror"
	"github.com/koulaxizis/oros-drive/vdisk/fusefs"
)

const mountSupported = true

// diskWriteBack: the folder keeps working without the network and a
// save that cannot go up waits in the outbox (vdisk VD-WB).
const diskWriteBack = true

// syncMount mounts or unmounts the orOS disk to match the settings and
// the lock: mounted while a folder is chosen and the vault is unlocked.
func (s *Service) syncMount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// MOUNT-ON (USB beta.20 laptop test, Chris 2026-12-25): the whole
	// orOS disk is shown at ~/orOS by default, as the Explorer folder on
	// Windows, once signed in and unlocked; a person who turned it off
	// (MountSet) keeps it off. The folder must be empty, as always.
	if s.settings.Mount == "" && !s.settings.MountSet && s.vkey != nil && s.store() != nil && s.signal == "" && diskWriteBack {
		if m := defaultMount(); m != "" {
			s.settings.Mount, s.settings.MountSet = m, true
			if err := s.settings.Save(); err != nil {
				s.settings.Mount, s.settings.MountSet = "", false
			}
		}
	}
	want := s.settings.Mount
	if s.vkey == nil || s.store() == nil || s.signal != "" { // SOS-1: no disk while the cloud holds a signal
		want = ""
	}
	// The computer's own Drive folder and every mirrored folder's orOS
	// folder are on this computer already: the folder does not show
	// them (HIDE-OWN, as on Windows).
	hide := ownFolders(*s.settings)
	if s.mnt.srv != nil && s.mnt.path == want && s.diskKey == s.vkey {
		if m, ok := s.mnt.srv.(*fuseMount); ok {
			m.hide.Set(hide...)
		}
		s.sendPendingLocked()
		return
	}
	if s.mnt.srv != nil {
		if err := s.mnt.srv.Unmount(); err != nil {
			s.mnt.err = err.Error() // busy: a program still has a file open
			return
		}
		s.mnt.srv = nil
	}
	s.mnt.path, s.mnt.err = want, ""
	if want == "" {
		return
	}
	d, err := s.diskLocked()
	if err != nil {
		s.mnt.err = err.Error()
		return
	}
	if err := os.MkdirAll(want, 0o755); err != nil {
		s.mnt.err = err.Error()
		return
	}
	if ents, err := os.ReadDir(want); err != nil || len(ents) > 0 {
		if err == nil {
			err = errors.New("the folder must be empty")
		}
		s.mnt.err = err.Error()
		return
	}
	h := &fusefs.Hide{}
	h.Set(hide...)
	srv, err := fusefs.Mount(d, want, h)
	if err != nil {
		s.mnt.err = err.Error()
		return
	}
	s.mnt.srv = &fuseMount{Server: srv, hide: h}
	s.sendPendingLocked()
}

// fuseMount is the mounted folder and the folders it hides.
type fuseMount struct {
	*fuse.Server
	hide *fusefs.Hide
}

// sendPendingLocked sends the folder's outbox in the background (every
// 30 seconds with the poll, and at each mount); SendPending runs once
// at a time and stops while the network is still away.
func (s *Service) sendPendingLocked() {
	if d := s.disk; d != nil && s.diskKey == s.vkey {
		s.syncOffline(d) // PIN-L: the offline folders, every 10 minutes
		go func() {
			// Only what went is logged: while the network is away
			// every poll would fail the same way.
			if sent, left, _ := d.SendPending(); sent > 0 {
				s.addEvent(mirror.Event{Time: time.Now(), Kind: "outbox", Folder: "orOS",
					Detail: fmt.Sprintf("%d saved offline sent, %d waiting", sent, left)})
			}
		}()
	}
}

func (s *Service) unmount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unmountLocked()
}

// eraseMountLocked (SOS-1): a FUSE folder keeps nothing of its own (the
// copies are in the cache, which the caller removes), so it is only
// let go.
func (s *Service) eraseMountLocked(dir string) { s.unmountLocked() }

func (s *Service) unmountLocked() {
	if s.mnt.srv != nil {
		if s.mnt.srv.Unmount() != nil {
			// A program still has a file open: detach the folder now
			// (it lets go when the program does) rather than leave a
			// dead mount behind when the app exits.
			if syscall.Unmount(s.mnt.path, syscall.MNT_DETACH) != nil {
				_ = exec.Command("fusermount3", "-u", "-z", s.mnt.path).Run()
			}
		}
		s.mnt.srv = nil
	}
}

// forgetMountLocked: a FUSE mount leaves nothing behind once unmounted.
func (s *Service) forgetMountLocked(old, now string) error { return nil }
