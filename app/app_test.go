package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

const pass = "app test passphrase"

// newService: settings in a temp folder, secrets in files there, the
// vault in a local folder that orOS (here: PutFiles) also writes.
func newService(t *testing.T) (*Service, string) {
	dir := t.TempDir()
	t.Setenv("OROS_DRIVE_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("OROS_DRIVE_NO_KEYRING", "1")
	t.Setenv("OROS_DRIVE_STORE_DIR", filepath.Join(dir, "cloud"))
	// MOUNT-ON shows the disk at ~/orOS by default: never the real home.
	t.Setenv("HOME", dir)
	s, err := NewService("test")
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestUnlockAddFolderAndSync(t *testing.T) {
	s, dir := newService(t)
	if err := s.Unlock(pass, false); err != ErrNoVault {
		t.Fatalf("want ErrNoVault, got %v", err)
	}
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlock("wrong", false); err == nil {
		t.Fatal("a wrong passphrase unlocked")
	}
	docs := filepath.Join(dir, "Docs")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(docs, "a.txt"), []byte("hello"), 0o644)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(docs, "a.txt"), old, old)
	p, err := s.AddFolder(docs, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Remote, "/internal/Drive/") || !strings.HasSuffix(p.Remote, "/Docs") {
		t.Fatal(p.Remote)
	}
	if _, err := s.AddFolder(filepath.Join(docs, "sub"), ""); err == nil {
		t.Fatal("a folder inside a mirrored folder was accepted")
	}
	if _, err := s.SyncOnce(); err != nil {
		t.Fatal(err)
	}
	// orOS (with the passphrase) sees the file.
	v := vault.New(s.Store, vault.NewPassphrase(pass))
	r, err := v.FetchManifest()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := r.Files[p.Remote+"/a.txt"]
	if !ok {
		t.Fatalf("manifest %v", r.Paths())
	}
	if b, _ := v.Download(e); string(b) != "hello" {
		t.Fatal(string(b))
	}
	// A restarted app keeps the key (no passphrase needed).
	s2, err := NewService("test")
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Status().Unlocked {
		t.Fatal("key not kept")
	}
	if err := s2.SetPrefs(Prefs{Device: strPtr("Other")}); err == nil {
		t.Fatal("renamed the computer while folders are mirrored")
	}
}

func strPtr(s string) *string { return &s }

func TestResetVaultIsNotRebuiltWithTheOldKey(t *testing.T) {
	s, dir := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(dir, "Docs")
	os.MkdirAll(docs, 0o755)
	if _, err := s.AddFolder(docs, ""); err != nil {
		t.Fatal(err)
	}
	// orOS's reset wipes /vault and another device starts a new one.
	os.RemoveAll(filepath.Join(dir, "cloud"))
	other := vault.New(vault.NewDirStore(filepath.Join(dir, "cloud")), vault.NewPassphrase("new passphrase"))
	if _, err := other.LoadKeys(true); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(docs, "a.txt"), []byte("x"), 0o644)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(docs, "a.txt"), old, old)
	s.Store = vault.NewDirStore(filepath.Join(dir, "cloud"))
	s.engine = nil
	if _, err := s.SyncOnce(); err == nil {
		t.Fatal("synced into a vault whose key file changed")
	}
	if st := s.Status(); st.NeedsKey != "reset" {
		t.Fatalf("needsKey %q", st.NeedsKey)
	}
	if _, ok, _ := s.Store.Rev(vault.ManifestKey); ok {
		t.Fatal("a manifest was written with the old key")
	}
}

func uiFor(t *testing.T) (*UI, *Service) {
	s, _ := newService(t)
	u := &UI{S: s, Token: "tok", Port: 47811}
	return u, s
}

func do(u *UI, method, path, body string, cookie bool, header bool, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if host == "" {
		host = "127.0.0.1:47811"
	}
	req.Host = host
	if cookie {
		req.AddCookie(&http.Cookie{Name: "orosdrive", Value: "tok"})
	}
	if header {
		req.Header.Set("X-OD", "1")
	}
	w := httptest.NewRecorder()
	u.Handler().ServeHTTP(w, req)
	return w
}

func TestSettingsPageGuards(t *testing.T) {
	u, _ := uiFor(t)
	if w := do(u, "GET", "/api/status", "", false, false, ""); w.Code != 403 {
		t.Fatal("status without cookie:", w.Code)
	}
	if w := do(u, "GET", "/api/status", "", true, false, "evil.example:47811"); w.Code != 403 {
		t.Fatal("rebound host:", w.Code)
	}
	if w := do(u, "POST", "/api/pause", `{"paused":true}`, true, false, ""); w.Code != 403 {
		t.Fatal("POST without the header:", w.Code)
	}
	if w := do(u, "GET", "/", "", false, false, ""); w.Code != 403 {
		t.Fatal("page without cookie:", w.Code)
	}
	w := do(u, "GET", "/?t=tok", "", false, false, "")
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Set-Cookie"), "SameSite=Strict") ||
		!strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatal("token link:", w.Code, w.Header())
	}
	if w := do(u, "GET", "/?t=nope", "", false, false, ""); strings.Contains(w.Header().Get("Set-Cookie"), "orosdrive") {
		t.Fatal("a wrong token set the cookie")
	}
	w = do(u, "GET", "/", "", true, false, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "app.js") ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatal("page:", w.Code)
	}
	w = do(u, "GET", "/api/status", "", true, false, "")
	var st struct {
		SignedIn bool `json:"signedIn"`
		Unlocked bool `json:"unlocked"`
	}
	json.Unmarshal(w.Body.Bytes(), &st)
	if w.Code != 200 || !st.SignedIn || st.Unlocked {
		t.Fatal("status:", w.Code, w.Body.String())
	}
	w = do(u, "POST", "/api/unlock", `{"passphrase":"p1"}`, true, true, "")
	if !strings.Contains(w.Body.String(), "noVault") {
		t.Fatal("unlock on an empty vault:", w.Body.String())
	}
	w = do(u, "POST", "/api/unlock", `{"passphrase":"p1","create":true}`, true, true, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = do(u, "POST", "/api/folders/add", `{"path":"relative/path"}`, true, true, "")
	if w.Code != 400 {
		t.Fatal("relative path accepted")
	}
	w = do(u, "GET", "/api/browse?path=", "", true, false, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"roots"`) {
		t.Fatal(w.Body.String())
	}
}

// Two callers at once (the screen and the background worker on
// Android): the second gets "busy" and runs nothing.
func TestSyncOnceNeverOverlaps(t *testing.T) {
	s, _ := newService(t)
	if err := s.Unlock(pass, true); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.syncing = true
	s.mu.Unlock()
	busy, err := s.SyncOnce()
	if err != nil || !busy {
		t.Fatalf("busy=%v err=%v", busy, err)
	}
	s.mu.Lock()
	s.syncing = false
	s.mu.Unlock()
	if busy, err := s.SyncOnce(); err != nil || busy {
		t.Fatalf("busy=%v err=%v", busy, err)
	}
}

// The space view and the clean-up through the settings page.
func TestUsageAndCleanUpFromThePage(t *testing.T) {
	u, _ := uiFor(t)
	if w := do(u, "POST", "/api/unlock", `{"passphrase":"p1","create":true}`, true, true, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	v := vault.New(u.S.Store, vault.NewPassphrase("p1"))
	v.PutFiles(map[string]vault.File{"/internal/a.txt": {Data: []byte("one")}}, nil)
	v.PutFiles(map[string]vault.File{"/internal/a.txt": {Data: []byte("two")}}, nil)
	old := time.Now().Add(-vault.MinAge - time.Hour)
	objs, _ := filepath.Glob(filepath.Join(os.Getenv("OROS_DRIVE_STORE_DIR"), "objects", "*"))
	for _, p := range objs {
		os.Chtimes(p, old, old)
	}
	var us vault.Usage
	w := do(u, "GET", "/api/usage", "", true, false, "")
	json.Unmarshal(w.Body.Bytes(), &us)
	if w.Code != 200 || us.Files != 1 || us.Objects != 2 || us.Free != 1 {
		t.Fatal(w.Body.String())
	}
	if w := do(u, "POST", "/api/cleanup", `{}`, true, false, ""); w.Code != 403 {
		t.Fatal("clean-up without the header:", w.Code)
	}
	w = do(u, "POST", "/api/cleanup", `{}`, true, true, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"removed":1`) {
		t.Fatal(w.Body.String())
	}
	r, _ := v.FetchManifest()
	if b, err := v.Download(r.Files["/internal/a.txt"]); err != nil || string(b) != "two" {
		t.Fatal(string(b), err)
	}
}

// The tray icon setting is kept, and the app hears about it at once
// (cmd/orosdrive hides the icon from the change callback).
func TestTraySettingIsKeptAndAnnounced(t *testing.T) {
	s, _ := newService(t)
	if s.Status().Settings.NoTray {
		t.Fatal("the icon shows by default")
	}
	heard := make(chan bool, 4)
	s.OnChange(func() { heard <- s.Status().Settings.NoTray })
	s.OnChange(func() {}) // a second listener (the tray) does not replace the first
	off := false
	if err := s.SetPrefs(Prefs{Tray: &off}); err != nil {
		t.Fatal(err)
	}
	select {
	case noTray := <-heard:
		if !noTray {
			t.Fatal("the change callback saw the icon still on")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hiding the icon was not announced")
	}
	s2, err := NewService("test")
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Status().Settings.NoTray {
		t.Fatal("the setting was not saved")
	}
}

func TestWebLink(t *testing.T) {
	for in, want := range map[string]bool{
		"https://www.dropbox.com/oauth2/authorize?x=1": true,
		"http://127.0.0.1:4321/":                       true,
		"HTTPS://cloud.example.org/login/v2/flow/abc":  true,
		`C:\Users\me\orOS`:                             false,
		"httpfoo.exe":                                  false,
		"file:///C:/Windows/System32/calc.exe":         false,
		"https:":                                       false,
		"":                                             false,
	} {
		if got := webLink(in); got != want {
			t.Errorf("webLink(%q) = %v, want %v", in, got, want)
		}
	}
}
