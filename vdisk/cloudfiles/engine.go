// Package cloudfiles shows the orOS disk (a vdisk.Disk) in a folder of
// Windows Explorer with the Cloud Files API, the placeholder system
// OneDrive uses (wave 6). Every file of the disk is a placeholder:
// listed with its name, size and date, its content downloaded when a
// program first reads it. Files written in the folder are uploaded.
//
// The engine here is the same on every system and is tested with a
// fake folder; cfapi_windows.go is the Windows side (placeholders and
// the callbacks Windows makes when a file is read, deleted or renamed).
//
// It follows the rules of vdisk and the mirror:
//   - an upload names the version it started from, so a file changed
//     in orOS meanwhile is kept beside it as a conflict copy (FILES-V);
//   - a file changed here is never replaced or removed: only
//     placeholders Windows marks "in sync" are updated or deleted, and
//     a deleted file that holds downloaded content goes to the trash;
//   - an empty or reset vault (no manifest) deletes nothing (VD-1), and
//     more than MaxDeletes deletions at once wait;
//   - lock, swap and temp files (mirror.Ignored) stay in the folder.
package cloudfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
	"github.com/koulaxizis/oros-drive/vdisk"
)

var (
	// ErrBusy: a program has the file open for writing; try again later.
	ErrBusy = errors.New("file is open in another program")
	// ErrChanged: the file changed since it was looked at; nothing done.
	ErrChanged = errors.New("file changed meanwhile")
)

// Entry is one file or folder found in the local folder.
type Entry struct {
	Dir         bool
	Placeholder bool // made by the engine (or converted after an upload)
	InSync      bool // Windows says it is unchanged since then
	Size        int64
	MTime       time.Time
	// Online: a placeholder whose content is not on this computer yet
	// (Windows downloads it when a program reads it).
	Online bool
	// Pin is what the person chose in Explorer: 1 "Always keep on this
	// device", -1 "Free up space", 0 neither (a folder's choice counts
	// for what is in it).
	Pin int8
}

// Local is the folder side. Paths are relative, with "/".
type Local interface {
	// Scan lists everything in the folder (it errors when the folder
	// itself is gone: an unplugged disk deletes nothing).
	Scan() (map[string]Entry, error)
	// Identity is the content hash a placeholder was made with.
	Identity(rel string) (string, error)
	// CreateFile makes a placeholder (no content, in sync) for i.
	CreateFile(rel string, i vdisk.Info) error
	// CreateDir makes a folder placeholder (in sync).
	CreateDir(rel string) error
	// Update gives an in-sync placeholder new content from orOS (its
	// local content is dropped); ErrChanged when it is not in sync.
	Update(rel string, i vdisk.Info) error
	// Snapshot copies the file's content to tmp for an upload.
	Snapshot(rel, tmp string) error
	// MarkInSync makes the file an in-sync placeholder of hash, only
	// when its content still hashes to it (else ErrChanged).
	MarkInSync(rel, hash string) error
	// MarkDirInSync makes a folder a placeholder.
	MarkDirInSync(rel string) error
	// Remove deletes an in-sync file (to the trash when its content
	// was downloaded) or an empty folder; ErrChanged when it changed.
	Remove(rel string, dir bool) error
	// Drop deletes an in-sync file here only (HIDE-OWN): its content
	// is in orOS and on this computer, so nothing goes to the trash and
	// nothing is read (a read of a placeholder whose content is not
	// here downloads it); ErrChanged when it is not in sync.
	Drop(rel string) error
	// Hydrate downloads an in-sync placeholder's content (KEEP-1).
	Hydrate(rel string) error
	// Dehydrate drops the downloaded content of an in-sync placeholder
	// (it stays in orOS); ErrChanged when it is not in sync.
	Dehydrate(rel string) error
	// Unpin clears Explorer's "Always keep on this device" on rel
	// (KEEP-OWN): only the choice changes, never the content.
	Unpin(rel string) error
}

// State values for folders: made here ("/"), seen in orOS ("/r"), or
// seen in orOS's folder list (VD-DIR, "/rl").
const (
	dirLocal  = "/"
	dirRemote = "/r"
	dirListed = "/rl"
)

func isDirState(s string) bool { return s == dirLocal || s == dirRemote || s == dirListed }

// dirStateOf is the state of a folder orOS has.
func dirStateOf(st vdisk.DirState) string {
	switch {
	case st.Listed:
		return dirListed
	case st.Exists:
		return dirRemote
	}
	return dirLocal
}

// Engine keeps a Local folder and a Disk the same.
type Engine struct {
	Disk       *vdisk.Disk
	Local      Local
	StatePath  string        // what both sides last agreed on; "" = memory only
	MaxDeletes int           // deletions carried out in one pass; 0 = 50
	Settle     time.Duration // a file changed this recently is still being written; 0 = 2 s
	Grace      time.Duration // a synced file missing this long without a delete callback was deleted; 0 = 30 s
	GOOS       string        // names the folder can hold; "" = runtime.GOOS
	Now        func() time.Time
	Logf       func(kind, rel, detail string)

	// A full copy here (KEEP-1): see SetKeep. KeepFree is the free
	// space a download never goes below (0 = 5 GB), KeepBatch the bytes
	// downloaded in one pass (0 = 512 MB; at least one file), FreeSpace
	// the free space of the folder's disk (nil = not checked).
	KeepFree  int64
	KeepBatch int64
	FreeSpace func() (int64, error)

	mu       sync.Mutex
	keep     bool
	keepSkip []string             // rel folders Keep leaves on demand
	hide     []string             // rel folders not shown here at all (HIDE-OWN)
	keepErr  map[string]time.Time // a download that failed waits a while
	loaded   bool
	dirty    bool
	state    map[string]string    // rel → content hash, or dirLocal / dirRemote
	missing  map[string]time.Time // synced, gone here, no delete callback yet
	leaving  map[string]time.Time // told orOS of its deletion or move; Windows has not finished it
	tooBig   map[string]string    // rel → size/mtime that was refused

	// Held deletions (more than MaxDeletes at once): what the person
	// sees, the set already logged (one "held" event per new set, not
	// one per pass) and the set they allowed. Kept in memory only: after
	// a restart the brake holds again and asks again.
	held     Held
	logged   map[string]string // kind → sig
	approved map[string]string // kind → sig
}

// Held is the deletions a pass did not carry out because there were
// more than MaxDeletes. Gone: deleted in orOS, would leave this folder
// (downloaded content goes to the trash). Lost: deleted here, would be
// deleted in orOS. Each list is sorted; its Sig names exactly that set,
// so an approval never covers a set that changed since it was shown.
type Held struct {
	Gone    []string `json:"gone,omitempty"`
	GoneSig string   `json:"goneSig,omitempty"`
	Lost    []string `json:"lost,omitempty"`
	LostSig string   `json:"lostSig,omitempty"`
}

// heldSig names a sorted set of paths.
func heldSig(paths []string) string {
	h := sha256.New()
	for _, p := range paths {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Held returns the deletions waiting now.
func (e *Engine) Held() Held {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.held
	h.Gone = append([]string(nil), h.Gone...)
	h.Lost = append([]string(nil), h.Lost...)
	return h
}

// ApproveHeld lets the next pass carry out the held set of kind ("gone"
// or "lost") named by sig. It reports false when that set is not the
// one waiting now (it changed, or nothing waits): nothing is approved.
func (e *Engine) ApproveHeld(kind, sig string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	cur := map[string]string{"gone": e.held.GoneSig, "lost": e.held.LostSig}[kind]
	if sig == "" || cur != sig {
		return false
	}
	if e.approved == nil {
		e.approved = map[string]string{}
	}
	e.approved[kind] = sig
	return true
}

// brake decides about one kind of deletions: carried out (true) when
// within MaxDeletes or the person approved exactly this set; otherwise
// held, logged once per new set.
func (e *Engine) brake(kind, what string, paths []string) bool {
	sort.Strings(paths)
	sig := heldSig(paths)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.logged == nil {
		e.logged = map[string]string{}
	}
	if e.approved == nil {
		e.approved = map[string]string{}
	}
	set := func(p []string, sg string) {
		if kind == "gone" {
			e.held.Gone, e.held.GoneSig = p, sg
		} else {
			e.held.Lost, e.held.LostSig = p, sg
		}
	}
	if len(paths) <= e.maxDeletes() || e.approved[kind] == sig {
		delete(e.approved, kind)
		delete(e.logged, kind)
		set(nil, "")
		return true
	}
	delete(e.approved, kind) // an approval of another set lapses
	set(paths, sig)
	if e.logged[kind] != sig {
		e.logged[kind] = sig
		if e.Logf != nil {
			go e.Logf("held", "", fmt.Sprintf(what, len(paths)))
		}
	}
	return false
}

// splitOwn takes out of gone what needs no brake (DEL-OWN, Chris
// 2026-11-29): placeholders without downloaded content, and folders,
// in this computer's own Drive folder (the SetKeep skip folders,
// "Drive/<device>"). Those files are the mirrored folders' own: they
// were deleted there first, or the mirror's own brake holds them
// there, so a second question here asks about the same files twice.
// A shortcut keeps nothing (Remove still sends any content that came
// meanwhile to the trash); a folder goes only once it is empty. Files
// with content, and everything elsewhere in orOS, still wait.
func (e *Engine) splitOwn(gone []removal, local map[string]Entry) (free, rest []removal) {
	e.mu.Lock()
	own := append([]string(nil), e.keepSkip...)
	e.mu.Unlock()
	in := func(rel string) bool {
		for _, k := range own {
			if k != "" && strings.HasPrefix(rel, k+"/") {
				return true
			}
		}
		return false
	}
	for _, g := range gone {
		if in(g.rel) && (g.dir || local[g.rel].Online) {
			free = append(free, g)
		} else {
			rest = append(rest, g)
		}
	}
	return free, rest
}

// Report says what a pass could not do.
type Report struct {
	Held      int      // deletions waiting (more than MaxDeletes at once)
	LocalOnly []string // files too big for the vault
	Skipped   []string // names the folder cannot hold, or file/folder clashes
	Errors    []string
	Keep      KeepReport
	Hidden    int // shortcuts and folders of hidden folders that left here (HIDE-OWN)
}

// KeepReport is the full copy's progress (KEEP-1).
type KeepReport struct {
	On      bool  `json:"on"`
	Waiting int   `json:"waiting"`           // files still to download
	Bytes   int64 `json:"bytes"`             // their size
	Fetched int   `json:"fetched,omitempty"` // downloaded in this pass
	NoSpace bool  `json:"noSpace,omitempty"` // stopped: the disk is nearly full
	// Unpinned: "Always keep on this device" cleared in this computer's
	// own Drive folder in this pass (KEEP-OWN).
	Unpinned int `json:"unpinned,omitempty"`
}

// SetKeep turns the full copy on or off (true: something changed). skip names folders (relative,
// "/") whose files stay on demand: the computer's own Drive/<device>
// folder, whose files are already here as mirrored folders. Explorer's
// "Always keep on this device" and "Free up space" count either way.
// Shortcuts without content in skip leave without the brake (splitOwn).
func (e *Engine) SetKeep(on bool, skip ...string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	same := e.keep == on && len(e.keepSkip) == len(skip)
	for i := 0; same && i < len(skip); i++ {
		same = e.keepSkip[i] == skip[i]
	}
	e.keep = on
	e.keepSkip = append([]string(nil), skip...)
	return !same
}

// ErrHidden refuses a move into or out of a hidden folder (HIDE-OWN).
var ErrHidden = errors.New("this computer's own folder is not shown here")

// SetHide names folders (relative, "/") that this folder does not show
// at all (HIDE-OWN, Chris 2026-11-30): the computer's own folders,
// whose files are here already in the mirrored folders. orOS keeps
// them; here their shortcuts leave quietly (see hidePass). true:
// something changed.
func (e *Engine) SetHide(paths ...string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	same := len(e.hide) == len(paths)
	for i := 0; same && i < len(paths); i++ {
		same = e.hide[i] == paths[i]
	}
	e.hide = append([]string(nil), paths...)
	return !same
}

// hidden: rel is a hidden folder or inside one.
func (e *Engine) hidden(rel string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return under(e.hide, rel)
}

func under(dirs []string, rel string) bool {
	for _, k := range dirs {
		if k != "" && (rel == k || strings.HasPrefix(rel, k+"/")) {
			return true
		}
	}
	return false
}

// hidePass takes the hidden folders out of this pass (HIDE-OWN): orOS's
// files there are not shown, and what is here is never uploaded nor
// deleted in orOS. Only this computer's own shortcuts leave: an in-sync
// placeholder (removed with its downloaded content, never to the trash:
// it is in orOS and in the mirrored folders) and then the emptied
// placeholder folders. A file made or changed
// here stays as it is, listed under Skipped. Nothing in orOS changes.
func (e *Engine) hidePass(local map[string]Entry, remote map[string]vdisk.Info, rep *Report) {
	e.mu.Lock()
	hide := append([]string(nil), e.hide...)
	e.mu.Unlock()
	if len(hide) == 0 {
		return
	}
	for rel := range remote {
		if under(hide, rel) {
			delete(remote, rel)
		}
	}
	var dirs []string
	for rel, l := range local {
		if !under(hide, rel) {
			continue
		}
		delete(local, rel)
		if l.Dir {
			if l.Placeholder {
				dirs = append(dirs, rel)
			}
			continue
		}
		if !l.Placeholder || !l.InSync {
			rep.Skipped = append(rep.Skipped, rel)
			continue
		}
		// Drop, never Remove: Remove keeps downloaded content in the
		// trash, which here filled a disk with a second copy of the
		// whole own Drive folder (2026-12-12..19, 120 GB).
		switch err := e.Local.Drop(rel); {
		case err == nil:
			rep.Hidden++
		case errors.Is(err, ErrChanged):
			rep.Skipped = append(rep.Skipped, rel)
		case errors.Is(err, ErrBusy), errors.Is(err, os.ErrNotExist):
		default:
			e.logf("error", rel, "hide: "+err.Error())
		}
	}
	// Deepest first, so a folder is empty when its turn comes; a
	// folder that still holds something stays.
	sort.Slice(dirs, func(i, j int) bool {
		if a, b := strings.Count(dirs[i], "/"), strings.Count(dirs[j], "/"); a != b {
			return a > b
		}
		return dirs[i] > dirs[j]
	})
	for _, rel := range dirs {
		if e.Local.Remove(rel, true) == nil {
			rep.Hidden++
		}
	}
	for _, k := range hide {
		e.forget(k)
	}
}

// pinOf is the nearest choice made in Explorer for rel or a folder
// above it.
func pinOf(local map[string]Entry, rel string) int8 {
	for p := rel; p != "." && p != ""; p = path.Dir(p) {
		if l, ok := local[p]; ok && l.Pin != 0 {
			return l.Pin
		}
	}
	return 0
}

// keepPass downloads the in-sync placeholders a full copy (or a pin)
// wants, a batch per pass, never below KeepFree of free space; and
// drops the content of files the person freed in Explorer. Only
// in-sync placeholders whose content is what both sides agreed on are
// touched, so nothing changed here is lost.
func (e *Engine) keepPass(local map[string]Entry, remote map[string]vdisk.Info, rep *Report) {
	e.mu.Lock()
	on, skip := e.keep, e.keepSkip
	if e.keepErr == nil {
		e.keepErr = map[string]time.Time{}
	}
	e.mu.Unlock()
	state := e.snapshotState()
	now := e.now()
	rep.Keep.On = on
	own := func(rel string) bool {
		for _, k := range skip {
			if k != "" && (rel == k || strings.HasPrefix(rel, k+"/")) {
				return true
			}
		}
		return false
	}
	// KEEP-OWN (Chris 2026-11-30): this computer's own Drive folder is
	// never downloaded on its own, whatever Explorer was told for it or
	// above it. Its files are already here, in the mirrored folders, so
	// a copy here would only fill the disk a second time (and loop the
	// PC's files back onto the PC). "Always keep on this device" there
	// (set on the orOS folder and passed down by Explorer, or inherited
	// by new shortcuts) is cleared, and what any choice downloaded there
	// is freed again. Opening a file still downloads it on demand, and
	// a file opened like that stays as it is.
	chosen := map[string]bool{} // files Explorer had a choice for
	var unpin []string
	for rel, l := range local {
		if !own(rel) || !l.Placeholder || !l.InSync {
			continue
		}
		if l.Pin > 0 {
			unpin = append(unpin, rel)
		}
		if !l.Dir && pinOf(local, rel) != 0 {
			chosen[rel] = true
		}
	}
	sort.Strings(unpin)
	for _, rel := range unpin {
		if err := e.Local.Unpin(rel); err != nil && !errors.Is(err, os.ErrNotExist) {
			e.logf("error", rel, "unpin: "+err.Error())
			continue
		}
		l := local[rel]
		l.Pin = 0
		local[rel] = l
		rep.Keep.Unpinned++
	}
	var want []string
	for rel, l := range local {
		if l.Dir || !l.Placeholder || !l.InSync {
			continue
		}
		r, ok := remote[rel]
		if !ok || r.Dir || state[rel] != r.Hash {
			continue
		}
		pin := pinOf(local, rel)
		if own(rel) {
			if !chosen[rel] {
				continue
			}
			pin = -1
		}
		if pin < 0 {
			if !l.Online {
				switch err := e.Local.Dehydrate(rel); {
				case err == nil, errors.Is(err, ErrBusy), errors.Is(err, ErrChanged), errors.Is(err, os.ErrNotExist):
				default:
					e.logf("error", rel, err.Error())
				}
			}
			continue
		}
		if !l.Online {
			continue
		}
		if pin == 0 && !on {
			continue
		}
		want = append(want, rel)
		rep.Keep.Waiting++
		rep.Keep.Bytes += l.Size
	}
	sort.Strings(want)
	batch := e.KeepBatch
	if batch <= 0 {
		batch = 512 << 20
	}
	minFree := e.KeepFree
	if minFree <= 0 {
		minFree = 5 << 30
	}
	var done int64
	for _, rel := range want {
		size := local[rel].Size
		if rep.Keep.Fetched > 0 && done+size > batch {
			break
		}
		e.mu.Lock()
		failed, ok := e.keepErr[rel]
		e.mu.Unlock()
		if ok && now.Sub(failed) < 10*time.Minute {
			continue
		}
		if e.FreeSpace != nil {
			free, err := e.FreeSpace()
			if err == nil && free-size < minFree {
				rep.Keep.NoSpace = true
				break
			}
		}
		err := e.Local.Hydrate(rel)
		switch {
		case err == nil:
			done += size
			rep.Keep.Fetched++
			rep.Keep.Waiting--
			rep.Keep.Bytes -= size
		case errors.Is(err, ErrBusy), errors.Is(err, os.ErrNotExist):
		default:
			e.mu.Lock()
			e.keepErr[rel] = now
			e.mu.Unlock()
			e.logf("error", rel, "download: "+err.Error())
		}
	}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) maxDeletes() int {
	if e.MaxDeletes > 0 {
		return e.MaxDeletes
	}
	return 50
}

func (e *Engine) settle() time.Duration {
	if e.Settle > 0 {
		return e.Settle
	}
	return 2 * time.Second
}

func (e *Engine) grace() time.Duration {
	if e.Grace > 0 {
		return e.Grace
	}
	return 30 * time.Second
}

func (e *Engine) goos() string {
	if e.GOOS != "" {
		return e.GOOS
	}
	return runtime.GOOS
}

func (e *Engine) logf(kind, rel, detail string) {
	if e.Logf != nil {
		e.Logf(kind, rel, detail)
	}
}

func diskPath(rel string) string { return vdisk.Root + "/" + rel }

// syncable: a name both orOS and this folder can hold, not a temp file.
func (e *Engine) syncable(rel string) bool {
	if rel == "" || !mirror.RelOK(rel, e.goos()) {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if mirror.Ignored(seg) {
			return false
		}
	}
	return vdisk.Clean(diskPath(rel)) != ""
}

// ---------- state ----------

type stateFile struct {
	Files map[string]string `json:"files"`
}

func (e *Engine) load() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loaded {
		return nil
	}
	e.state = map[string]string{}
	e.missing = map[string]time.Time{}
	e.leaving = map[string]time.Time{}
	e.tooBig = map[string]string{}
	if e.StatePath != "" {
		b, err := os.ReadFile(e.StatePath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil {
			var sf stateFile
			if err := json.Unmarshal(b, &sf); err != nil {
				return fmt.Errorf("%s: %w", e.StatePath, err)
			}
			for k, v := range sf.Files {
				e.state[k] = v
			}
		}
	}
	e.loaded = true
	return nil
}

// Save writes the state when it changed.
func (e *Engine) Save() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.dirty || e.StatePath == "" {
		return nil
	}
	b, err := json.Marshal(stateFile{Files: e.state})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(e.StatePath), 0o700); err != nil {
		return err
	}
	tmp := e.StatePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, e.StatePath); err != nil {
		return err
	}
	e.dirty = false
	return nil
}

func (e *Engine) set(rel, v string) {
	e.mu.Lock()
	if e.state[rel] != v {
		e.state[rel] = v
		e.dirty = true
	}
	delete(e.missing, rel)
	e.mu.Unlock()
}

// forget drops rel and everything under it.
// filesUnder: orOS has a file inside folder rel.
func filesUnder(tree map[string]vdisk.Info, rel string) bool {
	pre := vdisk.Root + "/" + rel + "/"
	for p, i := range tree {
		if !i.Dir && strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

func (e *Engine) forget(rel string) {
	e.mu.Lock()
	for k := range e.state {
		if k == rel || strings.HasPrefix(k, rel+"/") {
			delete(e.state, k)
			delete(e.missing, k)
			e.dirty = true
		}
	}
	e.mu.Unlock()
}

func (e *Engine) snapshotState() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]string, len(e.state))
	for k, v := range e.state {
		out[k] = v
	}
	return out
}

// Synced returns what both sides last agreed on (for tests and status).
func (e *Engine) Synced() map[string]string {
	if e.load() != nil {
		return nil
	}
	return e.snapshotState()
}

// ---------- the pass ----------

type removal struct {
	rel string
	dir bool
}

// Pass brings both sides together once.
func (e *Engine) Pass() (Report, error) {
	var rep Report
	if err := e.load(); err != nil {
		return rep, err
	}
	tree, exists, err := e.Disk.Tree(false)
	if err != nil {
		return rep, err
	}
	local, err := e.Local.Scan()
	if err != nil {
		return rep, err
	}
	remote := map[string]vdisk.Info{}
	for p, i := range tree {
		rel := strings.TrimPrefix(p, vdisk.Root+"/")
		if e.syncable(rel) {
			remote[rel] = i
		} else if !mirror.Ignored(path.Base(rel)) {
			rep.Skipped = append(rep.Skipped, rel)
		}
	}
	e.mu.Lock()
	for rel := range local {
		if !e.syncable(rel) {
			delete(local, rel)
		}
		delete(e.missing, rel) // here again
	}
	for rel, since := range e.leaving {
		if _, ok := local[rel]; !ok || e.now().Sub(since) > 2*time.Minute {
			delete(e.leaving, rel) // done (or refused by something else)
		}
	}
	leaving := make([]string, 0, len(e.leaving))
	for rel := range e.leaving {
		leaving = append(leaving, rel)
	}
	e.mu.Unlock()
	e.hidePass(local, remote, &rep)
	isLeaving := func(rel string) bool {
		for _, k := range leaving {
			if rel == k || strings.HasPrefix(rel, k+"/") {
				return true
			}
		}
		return false
	}
	state := e.snapshotState()
	all := map[string]bool{}
	for rel := range local {
		all[rel] = true
	}
	for rel := range remote {
		all[rel] = true
	}
	for rel := range state {
		all[rel] = true
	}
	names := make([]string, 0, len(all))
	for rel := range all {
		names = append(names, rel)
	}
	sort.Strings(names) // a folder before what is in it

	var gone []removal        // deleted in orOS: remove here
	var lost []string         // deleted here while nobody listened: remove in orOS
	made := map[string]bool{} // folders created in this pass
	now := e.now()

	fail := func(rel string, err error) {
		rep.Errors = append(rep.Errors, rel+": "+err.Error())
		e.logf("error", rel, err.Error())
	}
	parents := func(rel string) error {
		for _, dir := range parentsOf(rel) {
			if _, ok := local[dir]; ok || made[dir] {
				continue
			}
			if err := e.Local.CreateDir(dir); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			made[dir] = true
			e.set(dir, dirRemote)
		}
		return nil
	}

	for _, rel := range names {
		l, lok := local[rel]
		r, rok := remote[rel]
		s, sok := state[rel]
		if lok && isLeaving(rel) {
			// Being deleted or moved: orOS already knows. Uploading it
			// now would bring it back.
			continue
		}
		switch {
		case lok && rok && l.Dir != r.Dir:
			rep.Skipped = append(rep.Skipped, rel)

		case lok && l.Dir:
			switch {
			case !l.Placeholder:
				// A folder made here: the manifest lists it (VD-DIR), so
				// orOS and the other devices get it, empty or not.
				if err := e.Disk.Mkdir(diskPath(rel)); err != nil && !errors.Is(err, vdisk.ErrExist) {
					fail(rel, err)
					continue
				}
				if err := e.Local.MarkDirInSync(rel); err != nil {
					fail(rel, err)
					continue
				}
				e.set(rel, dirStateOf(e.Disk.DirListed(diskPath(rel))))
			case rok:
				want := dirRemote
				if r.Listed {
					want = dirListed
				}
				if s != want {
					e.set(rel, want)
				}
			case (s == dirRemote || s == dirListed) && exists:
				// Gone from orOS: deleted there, it goes here too when
				// empty. Only a folder that was in orOS's folder list and
				// is missing from a manifest without one (an older orOS
				// rewrote it) is listed again: that says nothing.
				st := e.Disk.DirListed(diskPath(rel))
				if st.Deleted || st.Known || s == dirRemote {
					gone = append(gone, removal{rel, true})
					continue
				}
				if err := e.Disk.Mkdir(diskPath(rel)); err != nil && !errors.Is(err, vdisk.ErrExist) {
					fail(rel, err)
				}
			default:
				// A folder only this device knows (made before folders
				// synced, or while the manifest could not be written):
				// it is listed now, unless orOS deleted it meanwhile
				// (a tombstone), then it goes here too when empty.
				if e.Disk.DirListed(diskPath(rel)).Deleted && sok && exists {
					gone = append(gone, removal{rel, true})
					continue
				}
				if err := e.Disk.Mkdir(diskPath(rel)); err != nil && !errors.Is(err, vdisk.ErrExist) {
					fail(rel, err)
				}
				e.set(rel, dirStateOf(e.Disk.DirListed(diskPath(rel))))
			}

		case lok:
			e.passFile(rel, l, r, rok, s, sok, exists, now, &rep, &gone)

		case rok && r.Dir:
			if sok && isDirState(s) && !made[rel] {
				// Deleted here: its files go with it (each one below). A
				// listed folder with no file in it is taken out of orOS's
				// folder list (the delete callback did not carry it).
				if r.Listed && s == dirListed && exists {
					if st := e.Disk.DirListed(diskPath(rel)); st.Listed && !filesUnder(tree, rel) {
						if err := e.Disk.Remove(diskPath(rel), true); err != nil && !errors.Is(err, vdisk.ErrNotExist) {
							fail(rel, err)
							continue
						}
						e.forget(rel)
						e.logf("deleted-orOS", rel, "")
					}
				}
				continue
			}
			if made[rel] {
				continue
			}
			if err := parents(rel); err != nil {
				fail(rel, err)
				continue
			}
			if err := e.Local.CreateDir(rel); err != nil && !errors.Is(err, os.ErrExist) {
				fail(rel, err)
				continue
			}
			made[rel] = true
			if r.Listed {
				e.set(rel, dirListed)
			} else {
				e.set(rel, dirRemote)
			}

		case rok:
			if sok && s == r.Hash {
				// Synced, gone here, and no delete callback carried it
				// (the app was not running, or a program moved it to a
				// temp name and has not put the new version back yet).
				e.mu.Lock()
				since, ok := e.missing[rel]
				if !ok {
					e.missing[rel] = now
					since = now
				}
				e.mu.Unlock()
				if now.Sub(since) >= e.grace() {
					lost = append(lost, rel)
				}
				continue
			}
			// New in orOS, or changed there after it was deleted here
			// (an edit beats a deletion).
			if err := parents(rel); err != nil {
				fail(rel, err)
				continue
			}
			if err := e.Local.CreateFile(rel, r); err != nil {
				if errors.Is(err, os.ErrExist) {
					rep.Skipped = append(rep.Skipped, rel) // "A.txt" beside "a.txt"
				} else {
					fail(rel, err)
				}
				continue
			}
			e.set(rel, r.Hash)

		case sok:
			e.forget(rel)
		}
	}

	// Deletions, with the brakes the mirror has: more than MaxDeletes
	// wait until the person allows exactly that set (ApproveHeld).
	// Shortcuts without content in this computer's own Drive folder
	// leave without waiting (DEL-OWN): they hold nothing.
	free, braked := e.splitOwn(gone, local)
	gonePaths := make([]string, len(braked))
	for i, g := range braked {
		gonePaths[i] = g.rel
	}
	if !e.brake("gone", "%d files deleted in orOS", gonePaths) {
		rep.Held += len(braked)
		braked = nil
	}
	gone = append(free, braked...)
	if !e.brake("lost", "%d files missing here", append([]string(nil), lost...)) {
		rep.Held += len(lost)
		lost = nil
	}
	// Files first, then folders from the deepest.
	sort.Slice(gone, func(a, b int) bool {
		if gone[a].dir != gone[b].dir {
			return !gone[a].dir
		}
		return gone[a].rel > gone[b].rel
	})
	for _, g := range gone {
		err := e.Local.Remove(g.rel, g.dir)
		switch {
		case err == nil:
			e.forget(g.rel)
			e.logf("deleted-here", g.rel, "")
		case errors.Is(err, ErrChanged), errors.Is(err, ErrBusy):
			// Changed here meanwhile: it is uploaded on the next pass.
		case g.dir:
			// Not empty: something new here keeps it.
		default:
			fail(g.rel, err)
		}
	}
	for _, rel := range lost {
		err := e.Disk.Remove(diskPath(rel), false)
		if err != nil && !errors.Is(err, vdisk.ErrNotExist) {
			fail(rel, err)
			continue
		}
		e.forget(rel)
		e.logf("deleted-orOS", rel, "")
	}
	e.keepPass(local, remote, &rep)
	if err := e.Save(); err != nil {
		fail("", err)
	}
	return rep, nil
}

func (e *Engine) passFile(rel string, l Entry, r vdisk.Info, rok bool, s string, sok, exists bool, now time.Time, rep *Report, gone *[]removal) {
	if sok && isDirState(s) {
		sok, s = false, "" // was a folder
	}
	upload := !l.Placeholder || !l.InSync
	base := s
	if !upload && !sok {
		// A placeholder at a name we never synced (moved here under a
		// temp name, or state lost): adopt it when it matches.
		id, err := e.Local.Identity(rel)
		if err == nil && rok && id == r.Hash {
			e.set(rel, id)
			return
		}
		upload, base = true, ""
	}
	if upload {
		if now.Sub(l.MTime) < e.settle() {
			return // still being written
		}
		key := fmt.Sprintf("%d/%d", l.Size, l.MTime.UnixNano())
		e.mu.Lock()
		refused := e.tooBig[rel] == key
		e.mu.Unlock()
		if refused {
			rep.LocalOnly = append(rep.LocalOnly, rel)
			return
		}
		e.upload(rel, base, key, rep)
		return
	}
	switch {
	case !rok:
		if exists {
			*gone = append(*gone, removal{rel, false})
		}
	case r.Dir:
		rep.Skipped = append(rep.Skipped, rel)
	case r.Hash != s:
		// Changed in orOS; unchanged here.
		if err := e.Local.Update(rel, r); err != nil {
			if !errors.Is(err, ErrChanged) && !errors.Is(err, ErrBusy) {
				rep.Errors = append(rep.Errors, rel+": "+err.Error())
				e.logf("error", rel, err.Error())
			}
			return
		}
		e.set(rel, r.Hash)
		e.logf("updated-here", rel, "")
	}
}

func (e *Engine) upload(rel, base, key string, rep *Report) {
	f, err := e.Disk.TempFile()
	if err != nil {
		rep.Errors = append(rep.Errors, rel+": "+err.Error())
		return
	}
	tmp := f.Name()
	f.Close()
	defer os.Remove(tmp)
	if err := e.Local.Snapshot(rel, tmp); err != nil {
		if !errors.Is(err, ErrBusy) && !errors.Is(err, os.ErrNotExist) {
			rep.Errors = append(rep.Errors, rel+": "+err.Error())
			e.logf("error", rel, err.Error())
		}
		return
	}
	info, err := e.Disk.Put(diskPath(rel), tmp, base)
	switch {
	case errors.Is(err, vdisk.ErrTooBig):
		e.mu.Lock()
		e.tooBig[rel] = key
		e.mu.Unlock()
		rep.LocalOnly = append(rep.LocalOnly, rel)
		return
	case errors.Is(err, vdisk.ErrBadName), errors.Is(err, vdisk.ErrIsDir):
		rep.Skipped = append(rep.Skipped, rel)
		return
	case err != nil:
		rep.Errors = append(rep.Errors, rel+": "+err.Error())
		e.logf("error", rel, err.Error())
		return
	}
	// orOS now has this version, whatever happens here next.
	e.set(rel, info.Hash)
	e.logf("uploaded", rel, "")
	if err := e.Local.MarkInSync(rel, info.Hash); err != nil && !errors.Is(err, ErrChanged) && !errors.Is(err, ErrBusy) {
		rep.Errors = append(rep.Errors, rel+": "+err.Error())
	}
}

func parentsOf(rel string) []string {
	var out []string
	for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
		out = append([]string{dir}, out...)
	}
	return out
}

// ---------- what Windows tells the engine ----------

// Fetch returns a local copy of the content a placeholder was made
// with (its identity), for Windows to fill the file from.
func (e *Engine) Fetch(identity string) (string, error) {
	return e.Disk.FetchHash(identity)
}

// OnDelete: a program deletes a placeholder. The deletion goes to
// orOS first; when that fails the program's deletion fails too, so a
// deleted file never comes back on its own.
func (e *Engine) OnDelete(rel string) error {
	if err := e.load(); err != nil {
		return err
	}
	if !e.syncable(rel) || e.hidden(rel) {
		return nil // HIDE-OWN: leaving here never deletes in orOS
	}
	err := e.Disk.Remove(diskPath(rel), true)
	if err != nil && !errors.Is(err, vdisk.ErrNotExist) {
		return err
	}
	e.forget(rel)
	e.goingAway(rel)
	e.logf("deleted-orOS", rel, "")
	return e.Save()
}

// goingAway marks rel as told to orOS while Windows still carries the
// deletion or move out (a pass may run in between).
func (e *Engine) goingAway(rel string) {
	e.mu.Lock()
	e.leaving[rel] = e.now()
	e.mu.Unlock()
}

// OnRename: a program renames or moves a placeholder. in says whether
// each side is inside the folder.
func (e *Engine) OnRename(from, to string, fromIn, toIn bool) error {
	if err := e.load(); err != nil {
		return err
	}
	fromOK := fromIn && e.syncable(from)
	toOK := toIn && e.syncable(to)
	if hf, ht := fromOK && e.hidden(from), toOK && e.hidden(to); hf || ht {
		if hf && (ht || !toIn) {
			return nil // within it, or to the Recycle Bin: here only
		}
		// HIDE-OWN: a hidden folder is not shown here, so nothing moves
		// into or out of it: Windows refuses the move and both stay.
		return ErrHidden
	}
	switch {
	case fromOK && toOK:
		err := e.Disk.Rename(diskPath(from), diskPath(to))
		if errors.Is(err, vdisk.ErrNotExist) {
			return nil // not in orOS yet: the next pass uploads it
		}
		if err != nil {
			return err
		}
		e.mu.Lock()
		for k, v := range e.state {
			if k == from || strings.HasPrefix(k, from+"/") {
				delete(e.state, k)
				e.state[to+strings.TrimPrefix(k, from)] = v
			}
		}
		for k := range e.state {
			if k == to || strings.HasPrefix(k, to+"/") {
				delete(e.missing, k)
			}
		}
		e.dirty = true
		e.leaving[from] = e.now()
		e.mu.Unlock()
		e.logf("renamed-orOS", from, to)
		return e.Save()
	case fromOK && !toIn:
		return e.OnDelete(from) // moved out of the folder (or to the Recycle Bin)
	}
	// Renamed to a temp name (a program saving "write new, swap"), or
	// from one: orOS keeps the file; the version that lands back under
	// the real name is uploaded against it.
	return nil
}
