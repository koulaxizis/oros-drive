package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/koulaxizis/oros-drive/backup"
	"github.com/koulaxizis/oros-drive/internal/config"
)

// BACKUP-1 (orOS "Back up to a disk", Chris 2026-12-19): dated copies
// of chosen folders on a plugged disk, daily or each time the disk is
// plugged in. The copying rules are in package backup; here are the
// settings, the schedule and the page's calls. One backup runs at a
// time; a backup never waits for the cloud, the vault or the mirror.

// backupLook is how often the loop looks for the backup disks.
const backupLook = 20 * time.Second

type backupRun struct {
	here    map[string]bool // the disk was plugged in at the last look
	away    map[string]bool // unplugged (or the app started) since its last run
	running string          // the backup running now
	cancel  context.CancelFunc
	done    chan struct{}
	prog    *backup.Progress
	told    time.Time
	result  map[string]*backup.Result // this session's last finished run
}

// BackupState is a backup setting's live state for the page.
type BackupState struct {
	Here     bool             `json:"here"`
	Running  bool             `json:"running"`
	Progress *backup.Progress `json:"progress,omitempty"`
	// The last run of this session: files, links, removed old copies,
	// and up to 20 files that could not be read.
	Result *backup.Result `json:"result,omitempty"`
}

func (s *Service) backupInit() {
	if s.bk.here != nil {
		return
	}
	s.bk.here, s.bk.away, s.bk.result = map[string]bool{}, map[string]bool{}, map[string]*backup.Result{}
	for _, b := range s.settings.Backups {
		s.bk.away[b.ID] = true // a disk found at start counts as just plugged in
	}
}

func (s *Service) backupStatesLocked() map[string]BackupState {
	s.backupInit()
	out := map[string]BackupState{}
	for _, b := range s.settings.Backups {
		st := BackupState{Here: s.bk.here[b.ID], Running: s.bk.running == b.ID}
		if st.Running && s.bk.prog != nil {
			p := *s.bk.prog
			st.Progress = &p
		}
		if r := s.bk.result[b.ID]; r != nil {
			c := *r
			if len(c.Skipped) > 20 {
				c.Skipped = c.Skipped[:20]
			}
			st.Result = &c
		}
		out[b.ID] = st
	}
	return out
}

func (s *Service) backupIndexLocked(id string) int {
	for i, b := range s.settings.Backups {
		if b.ID == id {
			return i
		}
	}
	return -1
}

// backupDue is the schedule: "daily" once a day while the disk is
// plugged in, "plugged" each time the disk comes back (at most hourly);
// a failed run waits an hour, any run ten minutes.
func backupDue(b config.Backup, here, away bool, now time.Time) bool {
	if !here {
		return false
	}
	ms := now.UnixMilli()
	if ms-b.LastTry < (10 * time.Minute).Milliseconds() {
		return false
	}
	if b.Err != "" && ms-b.LastTry < time.Hour.Milliseconds() {
		return false
	}
	if b.When == "plugged" {
		return b.Last == 0 || (away && ms-b.Last >= time.Hour.Milliseconds())
	}
	return ms-b.Last >= (24 * time.Hour).Milliseconds()
}

// backupTick looks for each backup's disk and starts one that is due.
func (s *Service) backupTick(now time.Time) {
	s.mu.Lock()
	s.backupInit()
	list := append([]config.Backup{}, s.settings.Backups...)
	running := s.bk.running != ""
	s.mu.Unlock()
	changed := false
	start := ""
	for _, b := range list {
		h := backup.Here(b.Dest, b.DiskID) // disk access outside the lock
		s.mu.Lock()
		if s.bk.here[b.ID] != h {
			changed = true
		}
		s.bk.here[b.ID] = h
		if !h {
			s.bk.away[b.ID] = true
		}
		away := s.bk.away[b.ID]
		s.mu.Unlock()
		if start == "" && !running && backupDue(b, h, away, now) {
			start = b.ID
		}
	}
	if start != "" {
		if s.RunBackup(start) == nil {
			changed = false // RunBackup told the page
		}
	}
	if changed {
		s.notify()
	}
}

// RunBackup starts a backup now (the page's "Back up now", or due).
func (s *Service) RunBackup(id string) error {
	s.mu.Lock()
	s.backupInit()
	if s.bk.running != "" {
		s.mu.Unlock()
		return errors.New("backup-busy")
	}
	i := s.backupIndexLocked(id)
	if i < 0 {
		s.mu.Unlock()
		return errors.New("no such backup")
	}
	b := &s.settings.Backups[i]
	job := backup.Job{Dest: b.Dest, DiskID: b.DiskID, Device: s.settings.Device, Sources: backup.Labels(b.Folders), Keep: b.Keep, SkipCache: b.SkipCache}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.bk.running, s.bk.cancel, s.bk.done, s.bk.prog = id, cancel, done, &backup.Progress{}
	s.bk.away[id] = false
	b.LastTry = time.Now().UnixMilli()
	s.settings.Save()
	s.mu.Unlock()
	s.notify()
	go func() {
		defer close(done)
		res, err := backup.Run(ctx, job, backup.Options{Progress: s.backupProgress})
		s.mu.Lock()
		s.bk.running, s.bk.cancel, s.bk.prog = "", nil, nil
		if i := s.backupIndexLocked(id); i >= 0 {
			b := &s.settings.Backups[i]
			if err == nil {
				b.Last, b.Err, b.Snap = time.Now().UnixMilli(), "", res.Snapshot
				s.bk.result[id] = res
			} else {
				b.Err = backupErr(err)
			}
			s.settings.Save()
		}
		s.mu.Unlock()
		s.notify()
	}()
	return nil
}

func (s *Service) backupProgress(p backup.Progress) {
	s.mu.Lock()
	if s.bk.prog != nil {
		*s.bk.prog = p
	}
	tell := time.Since(s.bk.told) >= time.Second
	if tell {
		s.bk.told = time.Now()
	}
	s.mu.Unlock()
	if tell {
		s.notify()
	}
}

// backupErr is what the page shows for a run that did not finish: a
// code it translates, or the error itself.
func backupErr(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "backup-stopped"
	case errors.Is(err, backup.ErrNotHere):
		return backup.ErrNotHere.Error()
	case errors.Is(err, backup.ErrNoRoom):
		return backup.ErrNoRoom.Error()
	}
	return err.Error()
}

// StopBackup stops a running backup; what it wrote is removed.
func (s *Service) StopBackup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bk.running == id && s.bk.cancel != nil {
		s.bk.cancel()
	}
	return nil
}

// stopBackups stops a running backup and waits for it (app exit).
func (s *Service) stopBackups() {
	s.mu.Lock()
	done := s.bk.done
	if s.bk.cancel != nil {
		s.bk.cancel()
	}
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

// BackupInput is what the page sends to make or change a backup.
type BackupInput struct {
	ID      string   `json:"id"`
	Dest    string   `json:"dest"`
	Folders []string `json:"folders"`
	Keep    int      `json:"keep"`
	When    string   `json:"when"`
	// SkipCache: leave out cache folders (SKIP-CACHE).
	SkipCache bool `json:"skipCache"`
}

// SaveBackup makes or changes a backup setting. The chosen folder must
// be on a plugged disk now: it gets marked (backup.Prepare), so later
// runs write only to that disk.
func (s *Service) SaveBackup(in BackupInput) (config.Backup, error) {
	dest := strings.TrimSpace(in.Dest)
	if !filepath.IsAbs(dest) {
		return config.Backup{}, errors.New("choose a full folder path for the backup")
	}
	dest = filepath.Clean(dest)
	var folders []string
	seen := map[string]bool{}
	for _, f := range in.Folders {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !filepath.IsAbs(f) {
			return config.Backup{}, errors.New(f + " is not a full path")
		}
		f = filepath.Clean(f)
		if info, err := os.Stat(f); err != nil || !info.IsDir() {
			return config.Backup{}, errors.New(f + " is not a folder")
		}
		if seen[strings.ToLower(f)] {
			continue
		}
		seen[strings.ToLower(f)] = true
		folders = append(folders, f)
	}
	for _, a := range folders {
		for _, b := range folders {
			if a != b && inside(a, b) {
				return config.Backup{}, errors.New(a + " is inside " + b + "; choose one of them")
			}
		}
	}
	if cfg, err := config.Dir(); err == nil {
		for _, f := range folders {
			if inside(cfg, f) {
				return config.Backup{}, errors.New("this folder holds orOS Drive's own settings")
			}
		}
		if inside(dest, cfg) {
			return config.Backup{}, errors.New("this folder holds orOS Drive's own settings")
		}
	}
	keep := in.Keep
	if keep == 0 {
		keep = backup.DefaultKeep
	}
	when := in.When
	if when != "plugged" {
		when = "daily"
	}
	s.mu.Lock()
	device := s.settings.Device
	s.mu.Unlock()
	if err := backup.Check(backup.Job{Dest: dest, Device: device, Sources: backup.Labels(folders), Keep: keep}); err != nil {
		return config.Backup{}, err
	}
	if keep < 1 {
		return config.Backup{}, errors.New("keep at least 1 copy")
	}
	diskID, err := backup.Prepare(dest)
	if err != nil {
		return config.Backup{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backupInit()
	for _, b := range s.settings.Backups {
		// Two settings on one disk would remove each other's copies.
		if b.ID != in.ID && b.DiskID == diskID {
			return config.Backup{}, errors.New("backup-same-disk")
		}
	}
	nb := config.Backup{ID: in.ID, Dest: dest, DiskID: diskID, Folders: folders, Keep: keep, When: when, SkipCache: in.SkipCache}
	i := -1
	if in.ID != "" {
		if i = s.backupIndexLocked(in.ID); i < 0 {
			return config.Backup{}, errors.New("no such backup")
		}
		if s.bk.running == in.ID {
			return config.Backup{}, errors.New("backup-busy")
		}
		old := s.settings.Backups[i]
		if old.DiskID == diskID {
			nb.Last, nb.LastTry, nb.Snap = old.Last, old.LastTry, old.Snap
		}
		s.settings.Backups[i] = nb
	} else {
		nb.ID = randomID()
		s.settings.Backups = append(s.settings.Backups, nb)
		s.bk.away[nb.ID] = true
	}
	s.bk.here[nb.ID] = true
	if err := s.settings.Save(); err != nil {
		return config.Backup{}, err
	}
	go s.notify()
	return nb, nil
}

// RemoveBackup forgets a backup setting; the copies stay on the disk.
func (s *Service) RemoveBackup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.backupIndexLocked(id)
	if i < 0 {
		return nil
	}
	if s.bk.running == id && s.bk.cancel != nil {
		s.bk.cancel()
	}
	s.settings.Backups = append(s.settings.Backups[:i:i], s.settings.Backups[i+1:]...)
	go s.notify()
	return s.settings.Save()
}

func (s *Service) backupOf(id string) (config.Backup, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.backupIndexLocked(id)
	if i < 0 {
		return config.Backup{}, "", errors.New("no such backup")
	}
	return s.settings.Backups[i], s.settings.Device, nil
}

// BackupSnapshots lists the complete copies on the disk, newest first.
func (s *Service) BackupSnapshots(id string) ([]backup.Snapshot, error) {
	b, device, err := s.backupOf(id)
	if err != nil {
		return nil, err
	}
	return backup.List(b.Dest, b.DiskID, device)
}

// BackupFiles finds files in a copy, for restoring one.
func (s *Service) BackupFiles(id, snap, q string) (map[string]any, error) {
	b, device, err := s.backupOf(id)
	if err != nil {
		return nil, err
	}
	files, n, err := backup.Files(b.Dest, b.DiskID, device, snap, q, 200)
	if err != nil {
		return nil, err
	}
	return map[string]any{"files": files, "total": n}, nil
}

// RestoreBackup copies a folder or one file of a copy back next to the
// original, never over it, and returns where it went.
func (s *Service) RestoreBackup(id, snap, folder, rel string) (string, error) {
	s.mu.Lock()
	busy := s.bk.running == id
	s.mu.Unlock()
	if busy {
		return "", errors.New("backup-busy") // a run may remove an old copy
	}
	b, device, err := s.backupOf(id)
	if err != nil {
		return "", err
	}
	return backup.Restore(b.Dest, b.DiskID, device, snap, folder, rel)
}

// OpenBackup shows a copy (or the backup folder) in the file manager.
func (s *Service) OpenBackup(id, snap string) error {
	b, device, err := s.backupOf(id)
	if err != nil {
		return err
	}
	if !backup.Here(b.Dest, b.DiskID) {
		return backup.ErrNotHere
	}
	dir := backup.DeviceDir(b.Dest, device)
	if snap != "" {
		list, err := backup.List(b.Dest, b.DiskID, device)
		if err != nil {
			return err
		}
		found := false
		for _, x := range list {
			found = found || x.Name == snap
		}
		if !found {
			return backup.ErrNoSnapshot
		}
		dir = filepath.Join(dir, snap)
	}
	return Open(dir)
}
