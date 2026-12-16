package app

// Set up from orOS (PAIR-D, orOS USB Drive study ΔΓ, Chris 2026-12-14:
// «χωρίς δεύτερη είσοδο»): orOS on this computer hands over the sign-in
// it already has, the same bundle orOS's "Add a browser" gives a new
// browser (sync.js pairBundle, PAIR-1): the Dropbox refresh token or
// the WebDAV app password, and the sync passphrase. Drive takes it like a
// paired browser does:
//   - the sign-in is checked with the cloud before anything is saved;
//   - it is marked shared (Settings.SharedSignIn), so Drive's own sign
//     out only forgets it here and never revokes it (that would sign
//     orOS out too); a sign-in of Drive's own clears the mark;
//   - the passphrase only unlocks the vault key (Unlock), it is never
//     stored, as with `orosdrive unlock`;
//   - a Drive signed in to another account refuses (pair-other); one
//     signed in to the same cloud keeps its sign-in and is only unlocked;
//   - with Standard the usual folders follow (STD-1, FIT-1 first).
// The bundle reaches Drive only from orOS's launcher: POST /api/pair
// (the cookie and X-OD of every settings call) or `orosdrive pair` on
// standard input, never on a command line.

import (
	"errors"
	"strings"
	"time"

	"github.com/koulaxizis/oros-drive/dropbox"
	"github.com/koulaxizis/oros-drive/webdav"
)

// PairBundle is sync.js pairBundle's object (v 1).
type PairBundle struct {
	V        int    `json:"v"`
	Provider string `json:"p"`
	// Dropbox
	Refresh string  `json:"r,omitempty"`
	Access  string  `json:"a,omitempty"`
	Expiry  float64 `json:"e,omitempty"` // unix ms
	// Account (acc) is read for nothing: an email does not name a
	// Dropbox account (ACCT-1); the token itself is asked whose it is.
	Account *struct {
		Email string `json:"email"`
	} `json:"acc,omitempty"`
	// WebDAV
	Conf *struct {
		URL  string `json:"url"`
		User string `json:"user"`
		Dir  string `json:"dir"`
	} `json:"c,omitempty"`
	Secret string `json:"s,omitempty"`
	// The sync passphrase.
	Pass string `json:"pw"`
}

// PairResult is what Pair did.
type PairResult struct {
	SignedIn bool            `json:"signedIn"` // a new sign-in was saved
	Account  string          `json:"account,omitempty"`
	Standard *StandardResult `json:"standard,omitempty"`
	// Fit: the usual folders are bigger than the cloud's free space
	// (FIT-1); the sign-in and unlock stand, the folders wait for
	// "Add anyway" (POST /api/folders/standard with force).
	Fit *NoFitError `json:"fit,omitempty"`
	// StandardError: the usual folders could not be added for another
	// reason; the sign-in and unlock stand.
	StandardError string `json:"standardError,omitempty"`
}

var (
	ErrPairBad   = errors.New("pair-bad")
	ErrPairOther = errors.New("pair-other")
)

// printable is sync.js's /^[\x21-\x7e]{min,max}$/ for tokens.
func printable(s string, min, max int) bool {
	if len(s) < min || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// check is sync.js pairAdopt's shape check.
func (b PairBundle) check() error {
	if b.V != 1 || b.Pass == "" || len(b.Pass) > 1024 {
		return ErrPairBad
	}
	switch b.Provider {
	case "dropbox":
		if !printable(b.Refresh, 8, 2000) || (b.Access != "" && !printable(b.Access, 1, 4000)) {
			return ErrPairBad
		}
	case "webdav":
		if b.Conf == nil || strings.TrimSpace(b.Conf.User) == "" || b.Secret == "" || len(b.Secret) > 1024 {
			return ErrPairBad
		}
	default:
		return ErrPairBad
	}
	return nil
}

// pairAccount is the WebDAV account the bundle names, as
// Status().Account would show it ("" for Dropbox: a Dropbox account is
// known only by asking Dropbox, see sameDropbox).
func (b PairBundle) pairAccount() (string, error) {
	if b.Provider == "webdav" {
		conf, err := webdav.NormConf(b.Conf.URL, b.Conf.User, b.Conf.Dir)
		if err != nil {
			return "", err
		}
		return conf.Account(), nil
	}
	return "", nil
}

// dropboxTokens is the bundle's Dropbox sign-in (an access token for
// at most 4 hours).
func (b PairBundle) dropboxTokens() dropbox.Tokens {
	t := dropbox.Tokens{Refresh: b.Refresh}
	if b.Access != "" && b.Expiry > 0 {
		exp := time.UnixMilli(int64(b.Expiry))
		if max := time.Now().Add(4 * time.Hour); exp.After(max) {
			exp = max
		}
		t.Access, t.Expiry = b.Access, exp
	}
	return t
}

// whoIs asks Dropbox whose a token is. Tests replace it.
var whoIs = func(c *dropbox.Client) (*dropbox.Account, error) { return c.CurrentAccount() }

// bundleAccount asks Dropbox whose the bundle's sign-in is, with a plain
// client (nothing saved). A refused token is the bundle's fault.
func bundleAccount(b PairBundle) (*dropbox.Account, error) {
	a, err := whoIs(dropbox.New(b.dropboxTokens()))
	if err != nil {
		if errors.Is(err, dropbox.ErrNotConnected) || strings.Contains(err.Error(), "invalid_grant") {
			return nil, ErrPairBad
		}
		return nil, err
	}
	return a, nil
}

// sameDropbox: the bundle's sign-in is the Dropbox account this Drive
// is signed in to, by account_id (ACCT-1). Two accounts can share an
// email, so the email is never compared.
func (s *Service) sameDropbox(b PairBundle) (bool, error) {
	theirs, err := bundleAccount(b)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	ours, c := s.acctID, s.client
	s.mu.Unlock()
	if ours == "" && c != nil {
		a, err := whoIs(c)
		if err != nil {
			return false, err
		}
		ours = a.ID
		s.mu.Lock()
		if s.client == c {
			s.account, s.acctID = a.Email, a.ID
		}
		s.mu.Unlock()
	}
	return ours != "" && theirs.ID == ours, nil
}

// Pair signs in and unlocks with orOS's bundle, and with standard adds
// the usual folders.
func (s *Service) Pair(b PairBundle, standard bool) (PairResult, error) {
	var res PairResult
	if s.Folders != nil {
		return res, errors.New("not on this device")
	}
	if err := b.check(); err != nil {
		return res, err
	}
	want, err := b.pairAccount()
	if err != nil {
		return res, err
	}
	s.mu.Lock()
	in, have, unlocked, prov := s.store() != nil, s.account, s.vkey != nil, s.provider()
	s.mu.Unlock()
	if in {
		// Signed in already: the same cloud stays as it is.
		if prov != b.Provider || (want != "" && have != "" && !strings.EqualFold(want, have)) {
			return res, ErrPairOther
		}
		if prov == "dropbox" {
			same, err := s.sameDropbox(b)
			if err != nil {
				return res, err
			}
			if !same {
				return res, ErrPairOther
			}
		}
	} else {
		if err := s.pairSignIn(b); err != nil {
			return res, err
		}
		res.SignedIn = true
		unlocked = false
	}
	if !unlocked {
		if err := s.Unlock(b.Pass, false); err != nil {
			return res, err
		}
	}
	s.mu.Lock()
	res.Account = s.account
	s.mu.Unlock()
	if standard {
		st, err := s.AddStandard(false)
		res.Standard = &st
		var nf *NoFitError
		if errors.As(err, &nf) {
			res.Fit = nf
		} else if err != nil {
			res.StandardError = friendly(err)
		}
	}
	s.notify()
	s.Kick()
	return res, nil
}

// pairSignIn checks the shared sign-in with the cloud, then saves it
// marked shared.
func (s *Service) pairSignIn(b PairBundle) error {
	switch b.Provider {
	case "dropbox":
		// A plain client for the check: nothing is saved until it passes.
		c := dropbox.New(b.dropboxTokens())
		if _, err := whoIs(c); err != nil {
			// A refused token is the bundle's fault; anything else
			// (offline) is said as it is.
			if errors.Is(err, dropbox.ErrNotConnected) || strings.Contains(err.Error(), "invalid_grant") {
				return ErrPairBad
			}
			return err
		}
		if err := s.signedIn(c, c.Tokens()); err != nil {
			return err
		}
	case "webdav":
		conf, err := webdav.NormConf(b.Conf.URL, b.Conf.User, b.Conf.Dir)
		if err != nil {
			return err
		}
		c, err := webdav.Connect(conf, b.Secret)
		if err != nil {
			return err
		}
		if err := s.davSignedIn(c); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.settings.SharedSignIn = true
	err := s.settings.Save()
	s.mu.Unlock()
	return err
}
