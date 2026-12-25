// Package config keeps orOS Drive's settings: this computer's name in
// the vault, the mirrored folders and the safety limits. Secrets are
// not here (see package secret).
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/koulaxizis/oros-drive/mirror"
)

// Dir is the config folder; OROS_DRIVE_CONFIG overrides it (tests).
func Dir() (string, error) {
	if d := os.Getenv("OROS_DRIVE_CONFIG"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "orOS Drive"), nil
}

// Settings is app.json.
type Settings struct {
	Device      string        `json:"device"` // folder name of this computer under /Drive
	Folders     []mirror.Pair `json:"folders"`
	Paused      bool          `json:"paused,omitempty"`
	MaxFileMB   int           `json:"maxFileMB,omitempty"`  // 0 = app.DefaultMaxFileMB (4096; Android 500)
	MaxDeletes  int           `json:"maxDeletes,omitempty"` // 0 = 50
	Lang        string        `json:"lang,omitempty"`       // "en", "el" or "" (from the system)
	NoAutostart bool          `json:"noAutostart,omitempty"`
	// NoUpdateCheck: never ask GitHub for a newer release (UPD-1).
	NoUpdateCheck bool   `json:"noUpdateCheck,omitempty"`
	Mount         string `json:"mount,omitempty"` // folder showing the whole orOS disk (Linux); "" = off
	// MountSet: the person (or MOUNT-ON's first default) chose Mount, so
	// an empty Mount is their "off" and stays off.
	MountSet bool `json:"mountSet,omitempty"`
	// MountKeep: the Explorer folder keeps a full copy of every orOS
	// file on this computer, except this computer's own Drive folder
	// (KEEP-1). Off: files download when opened.
	MountKeep bool `json:"mountKeep,omitempty"`
	// NoTray: no icon in the system tray; starting the app again opens
	// the settings page (fewer icons next to orOS's own).
	NoTray bool `json:"noTray,omitempty"`
	// ManagedBy: the orOS program (installed orOS, orOS.exe or the
	// AppImage/deb launcher) that starts this app at login and shows it
	// in its own tray icon, so the computer has one orOS icon. "" = this
	// app starts and shows itself. A ManagedBy file that is gone (orOS
	// uninstalled) counts as "" and is cleared at the next start.
	ManagedBy string `json:"managedBy,omitempty"`
	// OwnAutostart: this app started at login by itself before orOS
	// took it over, so it does again when orOS lets go.
	OwnAutostart bool `json:"ownAutostart,omitempty"`
	// SOS: when this computer's orOS Drive erased itself after an SOS in
	// orOS (unix ms; SOS-1), so the page can say why it is signed out.
	SOS int64 `json:"sos,omitempty"`
	// SharedSignIn: the sign-in came from orOS on this computer (PAIR-D,
	// app/pair.go) and orOS uses it too, so signing out here only forgets
	// it and never revokes it. A sign-in of this app's own clears it.
	SharedSignIn bool `json:"sharedSignIn,omitempty"`
	// Backups: dated copies of folders on a plugged disk (BACKUP-1,
	// package backup, app/backup.go).
	Backups []Backup `json:"backups,omitempty"`
}

// Backup is one "Back up to a disk" setting.
type Backup struct {
	ID      string   `json:"id"`
	Dest    string   `json:"dest"`           // the folder chosen on the disk
	DiskID  string   `json:"diskID"`         // the disk's mark (backup.Prepare)
	Folders []string `json:"folders"`        // folders of this computer
	Keep    int      `json:"keep,omitempty"` // 0 = backup.DefaultKeep
	// When: "daily" (default) or "plugged" (each time the disk comes).
	When    string `json:"when,omitempty"`
	Last    int64  `json:"last,omitempty"`    // unix ms of the last complete copy
	LastTry int64  `json:"lastTry,omitempty"` // unix ms of the last start
	Err     string `json:"err,omitempty"`     // why the last run did not finish
	Snap    string `json:"snap,omitempty"`    // the last complete copy's folder
	// SkipCache leaves out cache folders (backup.CacheDir), off by default.
	SkipCache bool `json:"skipCache,omitempty"`
}

func settingsFile() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "app.json"), nil
}

// Load reads the settings; missing means defaults, with the device
// named after the computer.
func Load() (*Settings, error) {
	s := &Settings{}
	p, err := settingsFile()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, s); err != nil {
			return nil, err
		}
	}
	if s.Device == "" {
		s.Device = DefaultDevice()
	}
	return s, nil
}

// Save writes app.json atomically.
func (s *Settings) Save() error {
	p, err := settingsFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// StateDir, TrashDir and CacheDir sit beside app.json.
func StateDir() (string, error) { return sub("state") }
func TrashDir() (string, error) { return sub("Trash") }

// CacheDir holds the orOS disk's downloaded files (the mounted folder).
func CacheDir() (string, error) { return sub("cache") }

func sub(name string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, name), nil
}

// DeviceEnv names the device for a system whose computer name is the
// same everywhere: every orOS USB stick and installed orOS is called
// "oros", so they would all write into one Drive/oros folder (DEV-ID,
// Chris 2026-12-14). orOS USB sets it ("orOS USB 3f2a", from its data
// partition); a saved name in app.json still wins.
const DeviceEnv = "OROS_DRIVE_DEVICE"

// DefaultDevice is the computer's name, made safe as a folder name:
// DeviceEnv when set, otherwise the host name.
func DefaultDevice() string {
	if d := CleanName(os.Getenv(DeviceEnv)); d != "" {
		return d
	}
	h, _ := os.Hostname()
	h = CleanName(strings.SplitN(h, ".", 2)[0])
	if h == "" {
		return "Computer"
	}
	return h
}

// CleanName makes a name usable as one orOS folder name on every
// system: no slashes, no characters Windows refuses, no dots at the
// ends.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\<>:"|?*`, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Trim(strings.TrimSpace(s), ".")
	if len(s) > 64 {
		s = s[:64]
	}
	return strings.TrimSpace(s)
}
