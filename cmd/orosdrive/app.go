package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/koulaxizis/oros-drive/app"
	"github.com/koulaxizis/oros-drive/internal/config"
	"github.com/koulaxizis/oros-drive/internal/onelock"
	"github.com/koulaxizis/oros-drive/mirror"
)

// hasDesktop: a tray needs a graphical session (always there on
// Windows; on Linux, a display server).
func hasDesktop() bool {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	noTray := fs.Bool("no-tray", false, "no tray icon (servers); the settings page still works")
	background := fs.Bool("background", false, "do not open the settings page (start at login, or started by orOS)")
	fs.Parse(args)

	if link := app.Running(); link != "" {
		if !*background {
			return openURL(link)
		}
		return nil
	}
	// One app per user, even when the login start, orOS's tray and a
	// double click start it at the same moment.
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	lock, err := onelock.Take("orOS Drive", dir)
	if errors.Is(err, onelock.ErrHeld) {
		for i := 0; i < 50 && !*background; i++ {
			if link := app.Running(); link != "" {
				return openURL(link)
			}
			time.Sleep(200 * time.Millisecond)
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Release()
	s, err := app.NewService(version)
	if err != nil {
		return err
	}
	if s.LetGoIfOrphaned() {
		fmt.Fprintln(os.Stderr, "orOS, which showed orOS Drive in its tray icon, is gone: orOS Drive shows its own icon again.")
	}
	s.DropOwnAutostart()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer s.Shutdown() // unmount the orOS disk folder
	var quit func()
	ui, err := app.StartUI(s, func() { quit() })
	if err != nil {
		return err
	}
	defer ui.Close()
	go s.RefreshAccount()
	go s.Run(ctx)
	go s.CheckUpdates(ctx)

	st := s.Status()
	if !*background && (!st.SignedIn || !st.Unlocked || len(st.Settings.Folders) == 0) {
		_ = openURL(ui.URL())
	}
	fmt.Fprintln(os.Stderr, "orOS Drive is running. Settings:", ui.URL())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if *noTray || !hasDesktop() {
		done := make(chan struct{})
		quit = func() { close(done) }
		select {
		case <-sig:
		case <-done:
		}
		return nil
	}
	runWithTray(s, ui, sig, func(f func()) { quit = f })
	return nil
}

// trayHidden: the settings hide the icon, or orOS shows this app in its
// own tray icon (app/manage.go).
func trayHidden(s *app.Service) bool {
	st := s.Status()
	return st.Settings.NoTray || st.Managed
}

// runWithTray shows the tray icon unless the settings hide it, and
// blocks until the app should end. Hiding it (settings page) takes the
// icon away at once and the app goes on; showing it again works at
// once only if the icon was not shown yet in this run (systray runs
// once per process), otherwise from the next start. Without the icon,
// starting orOS Drive again opens the settings page (app.Running).
func runWithTray(s *app.Service, ui *app.UI, sig <-chan os.Signal, setQuit func(func())) {
	end := make(chan struct{})
	var endOnce sync.Once
	var mu sync.Mutex
	var current *app.Tray // the icon while it shows
	hiding := false
	stop := func() {
		endOnce.Do(func() { close(end) })
		mu.Lock()
		t := current
		mu.Unlock()
		if t != nil {
			t.Quit()
		}
	}
	setQuit(stop)
	wake := make(chan struct{}, 1)
	s.OnChange(func() {
		if trayHidden(s) {
			mu.Lock()
			t := current
			if t != nil {
				hiding = true
			}
			mu.Unlock()
			if t != nil {
				t.Quit()
			}
		}
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	go func() { <-sig; stop() }()
	shown := false
	for {
		select {
		case <-end:
			return
		default:
		}
		if !shown && !trayHidden(s) {
			shown = true
			t := &app.Tray{S: s, UI: ui}
			mu.Lock()
			current = t
			mu.Unlock()
			t.Run()
			mu.Lock()
			current = nil
			hid := hiding
			mu.Unlock()
			if !hid { // Quit in the menu, a signal or the settings page
				stop()
				return
			}
			continue
		}
		select {
		case <-end:
			return
		case <-wake:
		}
	}
}

func cmdOpen() error {
	link := app.Running()
	if link == "" {
		return errors.New("orOS Drive is not running: start it with `orosdrive run`")
	}
	fmt.Println(link)
	return openURL(link)
}

// call sends one request to the running app, so the CLI and the app
// never write the settings at the same time. ok = false: no app runs.
func call(path string, body any) (map[string]any, bool, error) {
	link := app.Running()
	if link == "" {
		return nil, false, nil
	}
	i := strings.Index(link, "/?t=")
	base, tok := link[:i], link[i+4:]
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", base+"/api/"+path, bytes.NewReader(b))
	req.Header.Set("X-OD", "1")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "orosdrive", Value: tok})
	res, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return nil, true, err
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != 200 {
		msg, _ := out["error"].(string)
		return nil, true, errors.New(msg)
	}
	return out, true, nil
}

func cmdUnlock() error {
	pass, err := readPassphrase()
	if err != nil {
		return err
	}
	out, running, err := call("unlock", map[string]any{"passphrase": pass})
	if running {
		if err != nil {
			if err.Error() == "locked" {
				return friendlyLocked()
			}
			return err
		}
		if out["noVault"] == true {
			return errors.New("there is no orOS vault in this cloud yet: sync once from orOS first, or start one from the settings page")
		}
		fmt.Println("Unlocked.")
		return nil
	}
	s, err := app.NewService(version)
	if err != nil {
		return err
	}
	if err := s.Unlock(pass, false); err != nil {
		if errors.Is(err, app.ErrNoVault) {
			return errors.New("there is no orOS vault in this cloud yet: sync once from orOS first, or start one from the settings page")
		}
		return err
	}
	fmt.Println("Unlocked. The vault key is kept in the system keychain.")
	return nil
}

func friendlyLocked() error {
	return errors.New("this passphrase does not open the vault (use the orOS sync passphrase)")
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	name := fs.String("name", "", "name of the folder in orOS (default: the folder's own name)")
	anyway := fs.Bool("anyway", false, "add it even when it is bigger than the cloud's free space")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("usage: orosdrive add [--name N] [--anyway] <folder>")
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return err
	}
	out, running, err := call("folders/add", map[string]any{"path": abs, "name": *name, "force": *anyway})
	if running {
		if err != nil {
			if err.Error() == "nofit" {
				return errors.New("the folder is bigger than the free space in the cloud; free some space, or add it with --anyway")
			}
			return err
		}
		fmt.Printf("Mirroring %s into orOS %v\n", abs, out["remote"])
		return nil
	}
	s, err := app.NewService(version)
	if err != nil {
		return err
	}
	p, err := s.AddFolderFit(abs, *name, *anyway)
	var nf *app.NoFitError
	if errors.As(err, &nf) {
		return fmt.Errorf("the folder holds %.1f MB, the cloud has %.1f MB free; free some space, or add it with --anyway", float64(nf.Size)/1048576, float64(nf.Free)/1048576)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Mirroring %s into orOS %s (start the app, or run `orosdrive sync`)\n", abs, p.Remote)
	return nil
}

func cmdFolders() error {
	st, err := config.Load()
	if err != nil {
		return err
	}
	if len(st.Folders) == 0 {
		fmt.Println("No mirrored folders. Add one with `orosdrive add <folder>`.")
		return nil
	}
	for _, p := range st.Folders {
		paused := ""
		if p.Paused {
			paused = "  (paused)"
		}
		fmt.Printf("%-20s %s  ->  %s%s\n", p.Name(), p.Local, p.Remote, paused)
	}
	return nil
}

func findFolder(st *config.Settings, key string) (mirror.Pair, bool) {
	for _, p := range st.Folders {
		if p.ID == key || strings.EqualFold(p.Name(), key) || p.Local == key {
			return p, true
		}
	}
	if abs, err := filepath.Abs(key); err == nil {
		for _, p := range st.Folders {
			if p.Local == abs {
				return p, true
			}
		}
	}
	return mirror.Pair{}, false
}

func cmdRemove(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: orosdrive remove <name or folder>")
	}
	st, err := config.Load()
	if err != nil {
		return err
	}
	p, ok := findFolder(st, args[0])
	if !ok {
		return fmt.Errorf("no mirrored folder %q", args[0])
	}
	if _, running, err := call("folders/remove", map[string]string{"id": p.ID}); running {
		if err != nil {
			return err
		}
	} else {
		s, err := app.NewService(version)
		if err != nil {
			return err
		}
		if err := s.RemoveFolder(p.ID); err != nil {
			return err
		}
	}
	fmt.Printf("Stopped mirroring %s. Its files stay here and in orOS.\n", p.Local)
	return nil
}

func cmdSync() error {
	if _, running, err := call("sync", map[string]any{}); running {
		if err != nil {
			return err
		}
		fmt.Println("Asked the running app to sync now.")
		return nil
	}
	s, err := app.NewService(version)
	if err != nil {
		return err
	}
	_, err = s.SyncOnce()
	st := s.Status()
	for _, e := range st.Events {
		fmt.Printf("%-14s %s/%s %s\n", e.Kind, e.Folder, e.Path, e.Detail)
	}
	if err != nil {
		return err
	}
	for _, p := range st.Settings.Folders {
		f := st.Folders[p.ID]
		line := f.State
		switch f.State {
		case mirror.StateHeld:
			line = fmt.Sprintf("held: %d deletions wait for a yes in the settings page", f.HeldDeletes)
		case mirror.StateMissing:
			line = "folder missing, nothing changed"
		case mirror.StateReset:
			line = "the vault is empty although this folder was synced; nothing changed"
		case mirror.StateError:
			line = "error: " + f.Error
		}
		fmt.Printf("%-20s %s\n", p.Name(), line)
	}
	if r := st.Last; r != nil {
		fmt.Printf("up %d, down %d, deleted here %d, deleted in orOS %d, conflicts %d, failed %d\n",
			r.Uploaded, r.Downloaded, r.DeletedLocal, r.DeletedRemote, r.Conflicts, r.Failed)
	}
	return nil
}

func cmdMount(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: orosdrive mount [<folder> | off]")
	}
	target := ""
	if len(args) == 0 || args[0] != "off" {
		if len(args) == 1 {
			target = args[0]
		} else if h, err := os.UserHomeDir(); err == nil {
			target = filepath.Join(h, "orOS")
		}
		abs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		target = abs
	}
	prefs := app.Prefs{Mount: &target}
	if _, running, err := call("prefs", prefs); running {
		if err != nil {
			return err
		}
	} else {
		s, err := app.NewService(version)
		if err != nil {
			return err
		}
		if err := s.SetPrefs(prefs); err != nil {
			return err
		}
	}
	switch {
	case target == "":
		fmt.Println("The orOS disk is no longer shown as a folder.")
	case app.Running() == "":
		fmt.Printf("The orOS disk will be shown at %s when orOS Drive runs (orosdrive run).\n", target)
	default:
		fmt.Printf("The orOS disk is shown at %s (files download when opened).\n", target)
	}
	return nil
}

func cmdManage(args []string) error {
	by := ""
	switch {
	case len(args) == 2 && args[0] == "--by":
		by = args[1]
	case len(args) == 1 && strings.HasPrefix(args[0], "--by="):
		by = strings.TrimPrefix(args[0], "--by=")
	case len(args) == 1 && args[0] == "off":
	default:
		return errors.New("usage: orosdrive manage --by <orOS program> | off")
	}
	if by != "" {
		abs, err := filepath.Abs(by)
		if err != nil {
			return err
		}
		by = abs
	}
	if _, running, err := call("manage", map[string]string{"by": by}); running {
		if err != nil {
			return err
		}
	} else {
		s, err := app.NewService(version)
		if err != nil {
			return err
		}
		if err := s.SetManaged(by); err != nil {
			return err
		}
	}
	if by == "" {
		fmt.Println("orOS Drive starts and shows itself again (its own tray icon).")
	} else {
		fmt.Printf("orOS (%s) now starts orOS Drive and shows it in its tray icon.\n", by)
	}
	return nil
}

// cmdPair takes orOS's sign-in on standard input (PAIR-D, app/pair.go):
// {"bundle": <sync.js pairBundle>}. It prints the result as JSON.
func cmdPair(args []string) error {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	standard := fs.Bool("standard", false, "also mirror the usual folders (Documents, Pictures, Music, Videos, Downloads, Desktop)")
	fs.Parse(args)
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<16))
	if err != nil {
		return err
	}
	var in struct {
		Bundle app.PairBundle `json:"bundle"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return app.ErrPairBad
	}
	out, running, err := call("pair", map[string]any{"bundle": in.Bundle, "standard": *standard})
	if running {
		if err != nil {
			return err
		}
		j, _ := json.Marshal(out)
		fmt.Println(string(j))
		return nil
	}
	s, err := app.NewService(version)
	if err != nil {
		return err
	}
	res, err := s.Pair(in.Bundle, *standard)
	if err != nil {
		return err
	}
	j, _ := json.Marshal(res)
	fmt.Println(string(j))
	return nil
}
