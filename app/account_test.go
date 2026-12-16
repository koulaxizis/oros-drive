//go:build !windows

package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/oros-drive/dropbox"
	"github.com/koulaxizis/oros-drive/internal/secret"
)

// ACCT-1 (Dropbox Platform, 2026-12): one email can belong to several
// Dropbox accounts (workspaces). Drive tells accounts apart by
// account_id only: a vault key is kept across a new sign-in only for
// the same account_id, and orOS's sign-in (PAIR-D) is the same account
// only when Dropbox says its token has the same account_id.
func TestDropboxAccountsAreTheirIDNotTheirEmail(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OROS_DRIVE_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("OROS_DRIVE_NO_KEYRING", "1")
	t.Setenv("HOME", filepath.Join(dir, "home"))
	// Two accounts, one email; tokens say whose they are.
	accounts := map[string]*dropbox.Account{
		"token-personal":  {ID: "dbid:personal", Email: "chris@example.com", Name: "Chris"},
		"token-personal2": {ID: "dbid:personal", Email: "chris@example.com", Name: "Chris"},
		"token-work":      {ID: "dbid:work", Email: "chris@example.com", Name: "Chris"},
	}
	asked := 0
	old := whoIs
	whoIs = func(c *dropbox.Client) (*dropbox.Account, error) {
		asked++
		if a := accounts[c.Tokens().Refresh]; a != nil {
			return a, nil
		}
		return nil, errors.New("account: 400 invalid_grant")
	}
	defer func() { whoIs = old }()

	s, err := NewService("test")
	if err != nil {
		t.Fatal(err)
	}
	signIn := func(tok string) {
		t.Helper()
		if err := s.signedIn(dropbox.New(dropbox.Tokens{Refresh: tok}), dropbox.Tokens{Refresh: tok}); err != nil {
			t.Fatal(err)
		}
	}
	key := func(id string) *secret.VaultKey {
		k := &secret.VaultKey{Key: make([]byte, 32), KeyFile: "f", Account: "chris@example.com", AccountID: id}
		s.mu.Lock()
		s.vkey = k
		s.mu.Unlock()
		return k
	}
	unlocked := func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.vkey != nil }

	signIn("token-personal")
	if s.acctID != "dbid:personal" || s.Status().Account != "chris@example.com" {
		t.Fatalf("account %q %q", s.acctID, s.Status().Account)
	}
	// The same account again keeps its key; the other account with the
	// same email does not, and neither does a key saved without an id.
	key("dbid:personal")
	signIn("token-personal2")
	if !unlocked() {
		t.Fatal("the key of the same account was dropped")
	}
	signIn("token-work")
	if unlocked() {
		t.Fatal("a key of another account with the same email was kept")
	}
	key("")
	signIn("token-personal")
	if unlocked() {
		t.Fatal("a key without an account id was kept across a new sign-in")
	}

	// orOS hands over a sign-in: the same email is not enough.
	key("dbid:personal")
	b := PairBundle{V: 1, Provider: "dropbox", Refresh: "token-work", Pass: pass}
	b.Account = &struct {
		Email string `json:"email"`
	}{Email: "chris@example.com"}
	if _, err := s.Pair(b, false); !errors.Is(err, ErrPairOther) {
		t.Fatal("another account with the same email:", err)
	}
	b.Account.Email = "someone-else@example.com" // shown only, never compared
	b.Refresh = "token-personal2"
	if res, err := s.Pair(b, false); err != nil || res.SignedIn {
		t.Fatalf("the same account: %+v %v", res, err)
	}
	b.Refresh = "token-revoked"
	if _, err := s.Pair(b, false); !errors.Is(err, ErrPairBad) {
		t.Fatal("a refused sign-in:", err)
	}
	// Not knowing our own id yet, Drive asks Dropbox before comparing.
	s.mu.Lock()
	s.acctID = ""
	s.mu.Unlock()
	before := asked
	b.Refresh = "token-personal2"
	if _, err := s.Pair(b, false); err != nil || asked != before+2 || s.acctID != "dbid:personal" {
		t.Fatalf("own id unknown: %v, asked %d", err, asked-before)
	}
}
