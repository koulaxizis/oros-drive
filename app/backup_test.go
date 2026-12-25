package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/backup"
	"github.com/koulaxizis/oros-drive/internal/config"
)

func waitBackup(t *testing.T, s *Service) {
	t.Helper()
	for i := 0; i < 3000; i++ {
		s.mu.Lock()
		r := s.bk.running
		s.mu.Unlock()
		if r == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the backup did not finish")
}

func TestBackUpToADisk(t *testing.T) {
	s, dir := newService(t)
	docs := filepath.Join(dir, "Docs")
	os.MkdirAll(filepath.Join(docs, "sub"), 0o755)
	os.WriteFile(filepath.Join(docs, "sub", "a.txt"), []byte("alpha"), 0o644)
	os.MkdirAll(filepath.Join(docs, "node_modules"), 0o755)
	os.WriteFile(filepath.Join(docs, "node_modules", "x.js"), []byte("x"), 0o644)
	disk := filepath.Join(dir, "USB")
	if _, err := s.SaveBackup(BackupInput{Dest: disk, Folders: []string{docs}}); err == nil {
		t.Fatal("a backup to a missing disk was saved")
	}
	os.MkdirAll(disk, 0o755)
	if _, err := s.SaveBackup(BackupInput{Dest: filepath.Join(docs, "b"), Folders: []string{docs}}); err == nil {
		t.Fatal("a backup inside its own folder was saved")
	}
	cfg, _ := config.Dir()
	os.MkdirAll(cfg, 0o700)
	if _, err := s.SaveBackup(BackupInput{Dest: disk, Folders: []string{filepath.Dir(cfg)}}); err == nil {
		t.Fatal("orOS Drive's own settings (and secrets) would go to the disk")
	}
	b, err := s.SaveBackup(BackupInput{Dest: disk, Folders: []string{docs}, When: "plugged", SkipCache: true})
	if err != nil {
		t.Fatal(err)
	}
	if b.Keep != backup.DefaultKeep || b.When != "plugged" || b.DiskID == "" || !b.SkipCache {
		t.Fatalf("saved %+v", b)
	}
	if _, err := s.SaveBackup(BackupInput{Dest: disk, Folders: []string{docs}}); err == nil || err.Error() != "backup-same-disk" {
		t.Fatalf("a second setting on the same disk: %v", err)
	}
	// Plugged in and never run: the loop starts it.
	s.backupTick(time.Now())
	waitBackup(t, s)
	st := s.Status()
	got := st.Settings.Backups[0]
	if got.Err != "" || got.Last == 0 || got.Snap == "" || !st.Backups[b.ID].Here || st.Backups[b.ID].Result.Files != 1 ||
		st.Backups[b.ID].Result.Caches != 1 || st.Backups[b.ID].Result.Checked != 1 {
		t.Fatalf("after the run: %+v %+v", got, st.Backups[b.ID])
	}
	// Just ran: not again at the next look.
	s.backupTick(time.Now())
	s.mu.Lock()
	r := s.bk.running
	s.mu.Unlock()
	if r != "" {
		t.Fatal("ran again at once")
	}
	list, err := s.BackupSnapshots(b.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %v", list, err)
	}
	to, err := s.RestoreBackup(b.ID, list[0].Name, "Docs", "sub/a.txt")
	if err != nil || filepath.Dir(to) != filepath.Join(docs, "sub") {
		t.Fatalf("restore %s %v", to, err)
	}
	// Unplugged: no run, the page says so.
	os.RemoveAll(disk)
	os.MkdirAll(disk, 0o755)
	if err := s.RunBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, s)
	s.backupTick(time.Now())
	st = s.Status()
	if st.Settings.Backups[0].Err != "backup-not-here" || st.Backups[b.ID].Here {
		t.Fatalf("unplugged: %+v", st.Settings.Backups[0])
	}
	if ents, _ := os.ReadDir(disk); len(ents) != 0 {
		t.Fatal("wrote to a folder that is not the backup disk")
	}
	if err := s.RemoveBackup(b.ID); err != nil || len(s.Status().Settings.Backups) != 0 {
		t.Fatal("not removed")
	}
	if _, err := os.Stat(filepath.Join(docs, "sub", "a.txt")); err != nil {
		t.Fatal("the source lost its file")
	}
}

func TestBackupSchedule(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	cases := []struct {
		name       string
		b          config.Backup
		here, away bool
		want       bool
	}{
		{"unplugged", config.Backup{}, false, true, false},
		{"daily, never ran", config.Backup{}, true, false, true},
		{"daily, ran today", config.Backup{Last: ago(3 * time.Hour), LastTry: ago(3 * time.Hour)}, true, true, false},
		{"daily, a day ago", config.Backup{Last: ago(25 * time.Hour), LastTry: ago(25 * time.Hour)}, true, false, true},
		{"failed lately", config.Backup{Err: "x", LastTry: ago(20 * time.Minute)}, true, true, false},
		{"just tried", config.Backup{LastTry: ago(time.Minute)}, true, true, false},
		{"plugged, never ran", config.Backup{When: "plugged"}, true, false, true},
		{"plugged, stayed in", config.Backup{When: "plugged", Last: ago(5 * time.Hour), LastTry: ago(5 * time.Hour)}, true, false, false},
		{"plugged, came back", config.Backup{When: "plugged", Last: ago(2 * time.Hour), LastTry: ago(2 * time.Hour)}, true, true, true},
		{"plugged, came back soon", config.Backup{When: "plugged", Last: ago(20 * time.Minute), LastTry: ago(20 * time.Minute)}, true, true, false},
	}
	for _, c := range cases {
		if got := backupDue(c.b, c.here, c.away, now); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestBackupPageCalls(t *testing.T) {
	s, dir := newService(t)
	docs := filepath.Join(dir, "Docs")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(docs, "a.txt"), []byte("a"), 0o644)
	disk := filepath.Join(dir, "USB")
	os.MkdirAll(disk, 0o755)
	u := &UI{S: s, Token: "tok"}
	h := u.Handler()
	call := func(method, path string, body any, xod bool) *httptest.ResponseRecorder {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, rd)
		r.Host = "127.0.0.1:0"
		r.AddCookie(&http.Cookie{Name: "orosdrive", Value: "tok"})
		if xod {
			r.Header.Set("X-OD", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	in := BackupInput{Dest: disk, Folders: []string{docs}, Keep: 3}
	if w := call("POST", "/api/backups/save", in, false); w.Code != http.StatusForbidden {
		t.Fatalf("a POST without X-OD: %d", w.Code)
	}
	w := call("POST", "/api/backups/save", in, true)
	if w.Code != 200 {
		t.Fatalf("save %d %s", w.Code, w.Body)
	}
	var b config.Backup
	json.Unmarshal(w.Body.Bytes(), &b)
	if w := call("POST", "/api/backups/run", map[string]string{"id": b.ID}, true); w.Code != 200 {
		t.Fatalf("run %d %s", w.Code, w.Body)
	}
	waitBackup(t, s)
	w = call("GET", "/api/backups/list?id="+b.ID, nil, false)
	var list []backup.Snapshot
	json.Unmarshal(w.Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("list %s", w.Body)
	}
	w = call("GET", "/api/backups/files?id="+b.ID+"&snap="+list[0].Name+"&q=a", nil, false)
	if !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("files %s", w.Body)
	}
	w = call("POST", "/api/backups/restore", map[string]string{"id": b.ID, "snap": list[0].Name, "folder": "Docs", "path": "a.txt"}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "backup ") {
		t.Fatalf("restore %d %s", w.Code, w.Body)
	}
	w = call("POST", "/api/backups/restore", map[string]string{"id": b.ID, "snap": "../x", "folder": "Docs", "path": "a.txt"}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("restore from a made-up copy: %d", w.Code)
	}
}
