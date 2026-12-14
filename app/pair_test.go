//go:build !windows

package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/oros-drive/internal/config"
	"github.com/koulaxizis/oros-drive/vault"
	"github.com/koulaxizis/oros-drive/webdav"
	"github.com/koulaxizis/oros-drive/webdav/davtest"
)

// PAIR-D: orOS hands over its own sign-in and passphrase. Nothing is
// saved before the cloud accepts it; the sign-in is marked shared, so
// signing out here never revokes it; another account is refused; the
// usual folders follow; a sign-in of Drive's own clears the mark.
func TestSetUpFromOrOSSignIn(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OROS_DRIVE_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("OROS_DRIVE_NO_KEYRING", "1")
	home := filepath.Join(dir, "home")
	t.Setenv("HOME", home)
	for _, n := range []string{"Documents", "Music"} {
		os.MkdirAll(filepath.Join(home, n), 0o755)
	}
	os.WriteFile(filepath.Join(home, "Documents", "a.txt"), []byte("hello"), 0o644)
	srv := davtest.New("chris", "app pass", "/remote.php/dav/files/chris")
	defer srv.Close()
	revoked := 0
	srv.Routes["DELETE /ocs/v2.php/core/apppassword"] = func(w http.ResponseWriter, r *http.Request) { revoked++ }
	url := srv.URL + "/remote.php/dav/files/chris"
	conf, _ := webdav.NormConf(url, "chris", "")
	// orOS made the vault already.
	if _, err := vault.New(webdav.New(conf, "app pass"), vault.NewPassphrase(pass)).LoadKeys(true); err != nil {
		t.Fatal(err)
	}

	s, err := NewService("test")
	if err != nil {
		t.Fatal(err)
	}
	bundle := func(secret, pw string) PairBundle {
		b := PairBundle{V: 1, Provider: "webdav", Secret: secret, Pass: pw}
		b.Conf = &struct {
			URL  string `json:"url"`
			User string `json:"user"`
			Dir  string `json:"dir"`
		}{URL: url, User: "chris"}
		return b
	}
	for _, bad := range []PairBundle{{}, {V: 1, Provider: "dropbox", Refresh: "short", Pass: pass}, {V: 2, Provider: "webdav", Pass: pass}, bundle("app pass", "")} {
		if _, err := s.Pair(bad, true); !errors.Is(err, ErrPairBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if _, err := s.Pair(bundle("wrong", pass), true); err == nil || s.Status().SignedIn {
		t.Fatal("a refused sign-in was kept:", err)
	}
	res, err := s.Pair(bundle("app pass", pass), true)
	if err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if !res.SignedIn || !st.SignedIn || !st.Unlocked || !s.settings.SharedSignIn {
		t.Fatalf("%+v %+v", res, st)
	}
	if res.Standard == nil || len(res.Standard.Added) != 2 || len(st.Settings.Folders) != 2 {
		t.Fatalf("usual folders: %+v", res.Standard)
	}
	if saved, _ := config.Load(); !saved.SharedSignIn {
		t.Fatal("the shared mark is not saved")
	}
	// The passphrase is not kept anywhere in the settings folder.
	filepath.Walk(filepath.Join(dir, "config"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			if b, _ := os.ReadFile(p); len(b) > 0 && contains(b, pass) {
				t.Fatalf("passphrase in %s", p)
			}
		}
		return nil
	})

	// The same cloud again: kept as it is. Another account: refused.
	if res, err := s.Pair(bundle("app pass", pass), false); err != nil || res.SignedIn {
		t.Fatalf("again: %+v %v", res, err)
	}
	other := bundle("app pass", pass)
	other.Conf.User = "dana"
	if _, err := s.Pair(other, false); !errors.Is(err, ErrPairOther) {
		t.Fatal("other account:", err)
	}

	// Signing out forgets the shared sign-in without revoking it.
	if err := s.Logout(); err != nil {
		t.Fatal(err)
	}
	if revoked != 0 || s.Status().SignedIn || s.settings.SharedSignIn {
		t.Fatalf("revoked %d", revoked)
	}
	// A sign-in of its own is revoked on sign out again.
	if _, err := s.Pair(bundle("app pass", pass), false); err != nil {
		t.Fatal(err)
	}
	s.Logout()
	if err := s.ConnectWebDAV(url, "chris", "app pass", ""); err != nil {
		t.Fatal(err)
	}
	if s.settings.SharedSignIn {
		t.Fatal("own sign-in still marked shared")
	}
	s.Logout()
	if revoked != 1 {
		t.Fatalf("own sign-in revoked %d times", revoked)
	}
}

func contains(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && (string(b) == s || indexOf(string(b), s) >= 0)
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}
