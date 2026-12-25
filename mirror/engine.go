// Package mirror keeps folders of this computer and folders of the
// orOS Vault the same, both ways, by the vault.js rules.
//
// A pass reads the cloud manifest once, scans every mirrored folder,
// decides each path with a three-way merge against what was synced
// last (decide.go), applies the cloud's changes here, then uploads
// this computer's changes and commits them in a manifest write that is
// conditional on the revision it read. A refused write means another
// device wrote in between: the pass starts again from a fresh read and
// never overwrites what it has not seen.
package mirror

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// DriveRoot is where mirrored folders live in the orOS disk. orOS
// lists these on demand (vault.js VD-OD): phones and browsers download
// a file only when it is opened.
const DriveRoot = vault.RootPath + "/Drive"

// Pair is one mirrored folder.
type Pair struct {
	ID     string `json:"id"`
	Local  string `json:"local"`  // absolute folder on this computer
	Remote string `json:"remote"` // "/internal/Drive/<device>/<name>"
	Paused bool   `json:"paused,omitempty"`
	// Libraries: library files (LibraryRel: .zim, offline maps, models)
	// are mirrored too; by default they stay where they are (LIB-1).
	Libraries bool `json:"libraries,omitempty"`
}

// Name is the folder's display name.
func (p Pair) Name() string { return path.Base(p.Remote) }

// Options tune the safety limits.
type Options struct {
	MaxFileSize int64         // bigger files stay on this computer only (default 500 MB)
	MaxDeletes  int           // more deletions than this in one folder wait for a yes (default 50)
	StableAfter time.Duration // a file changed more recently than this is still being written (default 3 s)
	BatchFiles  int           // uploads per manifest commit (default 100)
	BatchBytes  int64         // upload bytes per manifest commit (default 256 MB)
	// ChurnEvery: a file this engine sent up less than this ago, and
	// that changed again, waits for the rest of it (default 2 min).
	// REAPER's .oros-lock is rewritten every minute; each upload is a
	// write of the whole manifest, and orOS gives up a sync after three
	// refused writes, so a minute-by-minute writer starves it (CHURN-1).
	// Only small files wait (up to ChurnMax, heartbeat and lock files);
	// new files, deletions and bigger files (a saved .rpp) never wait.
	ChurnEvery time.Duration
	ChurnMax   int64 // default 64 KB
	// ConflictWait: the pause before a pass re-runs after a refused
	// manifest write, so the other writer's sync can finish (default
	// 10 s plus up to 20 s at random; negative = none).
	ConflictWait time.Duration
	// UploadFor: how long one pass keeps sending (default 3 min). The
	// smallest files and the deletions go first; when the time is up
	// after a committed batch, the pass ends and the next one starts at
	// once (Busy), so a long upload queue in one folder no longer holds
	// back REAPER's lock in another, a new small file or the downloads
	// that only a new pass reads (ORDER-1). Negative = no limit.
	UploadFor time.Duration
}

func (o Options) withDefaults() Options {
	if o.MaxFileSize <= 0 {
		o.MaxFileSize = 500 << 20
	}
	if o.MaxDeletes <= 0 {
		o.MaxDeletes = 50
	}
	if o.StableAfter == 0 {
		o.StableAfter = 3 * time.Second
	}
	if o.BatchFiles <= 0 {
		o.BatchFiles = 100
	}
	if o.BatchBytes <= 0 {
		o.BatchBytes = 256 << 20
	}
	if o.ChurnEvery == 0 {
		o.ChurnEvery = 2 * time.Minute
	}
	if o.ChurnMax <= 0 {
		o.ChurnMax = 64 << 10
	}
	if o.ConflictWait == 0 {
		o.ConflictWait = 10 * time.Second
	}
	if o.UploadFor == 0 {
		o.UploadFor = 3 * time.Minute
	}
	return o
}

// Event is one thing the engine did, for the activity list.
type Event struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"` // an Action name, "conflict-copy", "skip", "error"
	Folder string    `json:"folder"`
	Path   string    `json:"path"`
	Detail string    `json:"detail,omitempty"`
}

// Folder states.
const (
	StateOK      = "ok"
	StatePaused  = "paused"
	StateMissing = "missing" // the folder is gone (unplugged disk?): nothing is touched
	StateHeld    = "held"    // many deletions wait for the user's yes
	StateReset   = "reset"   // the vault is empty although this folder was synced
	StateError   = "error"
)

// FolderStatus is the outcome of a pass for one folder.
type FolderStatus struct {
	ID          string `json:"id"`
	State       string `json:"state"`
	Error       string `json:"error,omitempty"`
	Files       int    `json:"files"`
	HeldDeletes int    `json:"heldDeletes,omitempty"`
	// Held lists the held deletions (at most MaxHeldList, sorted by
	// path) so the person sees each file before saying yes; HeldSig
	// names the whole set, and only that set can be approved.
	Held      []HeldDelete `json:"held,omitempty"`
	HeldSig   string       `json:"heldSig,omitempty"`
	LocalOnly []string     `json:"localOnly,omitempty"` // too big to upload
	// LibraryOnly: library files left where they are (LIB-1), here or in
	// orOS, at most MaxHeldList.
	LibraryOnly []string  `json:"libraryOnly,omitempty"`
	Skipped     []string  `json:"skipped,omitempty"` // cloud names this system cannot hold, case clashes, unreadable
	LastSync    time.Time `json:"lastSync,omitempty"`
}

// HeldDelete is one held deletion. In says where the file was deleted:
// "here" (on this computer: the yes deletes it in orOS too) or "oros"
// (in orOS: the yes moves this computer's copy to the trash).
type HeldDelete struct {
	Path string `json:"p"`
	In   string `json:"in"`
}

// MaxHeldList caps the held list carried in a FolderStatus (the page
// asks for it every few seconds); HeldDeletes and HeldSig always cover
// the whole set.
const MaxHeldList = 20000

// heldSig names a set of held deletions (sorted), as cloudfiles does.
func heldSig(list []HeldDelete) string {
	h := sha256.New()
	for _, d := range list {
		h.Write([]byte(d.In))
		h.Write([]byte{1})
		h.Write([]byte(d.Path))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Result sums up a pass.
type Result struct {
	Uploaded      int  `json:"uploaded"`
	Downloaded    int  `json:"downloaded"`
	DeletedLocal  int  `json:"deletedLocal"`
	DeletedRemote int  `json:"deletedRemote"`
	Conflicts     int  `json:"conflicts"`
	Failed        int  `json:"failed"`
	Busy          bool `json:"busy"` // files were still being written: run again soon
	// Later: files that change again and again wait (CHURN-1); run
	// again after this long.
	Later   time.Duration            `json:"later,omitempty"`
	Folders map[string]*FolderStatus `json:"folders"`
	// Rev: the manifest revision this pass read or wrote last ("" with
	// no manifest). A write by orOS after it is a change this pass did
	// not see (POLL-1): compare with this, never with a revision read
	// after the pass.
	Rev string `json:"-"`
}

// Engine runs passes. One pass at a time.
type Engine struct {
	Vault    *vault.Vault
	StateDir string
	Trash    Trash
	Opt      Options
	Now      func() time.Time
	Log      func(Event)
	// Folder opens a pair's folder; nil = OSFolder on Pair.Local with
	// Trash (desktop). Android serves folders granted through the
	// system picker.
	Folder func(Pair) Folder
	// CanCreate: allowed to write the first manifest of an empty vault.
	// The app sets it only when the vault key in hand belongs to the
	// key file in the cloud, so a reset vault is never rebuilt with an
	// old key behind orOS's back.
	CanCreate func() error
	// Progress, when set, hears how far a pass's uploads are: once
	// when they start and after each file. Called with no lock held.
	Progress func(Progress)
	// Sleep waits before a re-run after a conflict; nil = time.Sleep.
	Sleep func(time.Duration)

	mu     sync.Mutex
	upAt   map[string]time.Time // vault path → when this engine last sent it up (CHURN-1)
	wants  map[string]bool      // DQ-1: orOS's asks read at the start of this pass
	dirOps []dirOp              // DIR-M: folder list changes this pass makes
}

// Progress is how far a pass's uploads are. Before the first call of a
// pass the folders are still being checked.
type Progress struct {
	Files     int   `json:"files"`     // files to send up in this pass
	FilesDone int   `json:"filesDone"` // of them handled (sent, failed or left for the next pass)
	Bytes     int64 `json:"bytes"`
	BytesDone int64 `json:"bytesDone"`
	// Folders: the same per mirrored folder (Pair.ID), only folders with
	// uploads in this pass. Each call gets its own copy.
	Folders map[string]FolderProgress `json:"folders,omitempty"`
	// Next (DQ-1): the files still waiting, in the order they go (at
	// most vault.QueueNext).
	Next []QueueItem `json:"next,omitempty"`
}

// QueueItem is one file still waiting to go up.
type QueueItem struct {
	Folder string `json:"folder"` // Pair.ID
	Path   string `json:"path"`   // inside the folder
	Size   int64  `json:"size"`
	Wanted bool   `json:"wanted,omitempty"` // orOS asked for it first
}

// FolderProgress is one folder's share of a pass's uploads.
type FolderProgress struct {
	Files     int   `json:"files"`
	FilesDone int   `json:"filesDone"`
	Bytes     int64 `json:"bytes"`
	BytesDone int64 `json:"bytesDone"`
}

var ErrTooManyConflicts = errors.New("the vault kept changing during the sync; will try again")

// conflictPause lets the writer that beat this pass finish its own
// sync (orOS pulls, merges and pushes the whole manifest) before this
// pass reads again; re-reading at once can win every race against it.
func (e *Engine) conflictPause() {
	d := e.Opt.withDefaults().ConflictWait
	if d < 0 {
		return
	}
	d += time.Duration(rand.Int64N(int64(2*d) + 1))
	if e.Sleep != nil {
		e.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (e *Engine) folder(p Pair) Folder {
	if e.Folder != nil {
		return e.Folder(p)
	}
	return &OSFolder{Root: p.Local, Name: p.Name(), Trash: e.Trash}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) log(kind, folder, p, detail string) {
	if e.Log != nil {
		e.Log(Event{Time: e.now(), Kind: kind, Folder: folder, Path: p, Detail: detail})
	}
}

// Sync runs one pass over pairs. approve maps a folder id to the
// HeldSig of the held deletions the user confirmed: only that exact set
// is carried out; a set that changed meanwhile stays held. Errors that stop the whole pass (no
// network, vault locked) are returned; per-folder trouble is in the
// result.
func (e *Engine) Sync(pairs []Pair, approve map[string]string) (*Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for tries := 0; ; tries++ {
		remote, err := e.Vault.FetchManifest()
		if err != nil {
			return nil, err
		}
		res, err := e.pass(remote, pairs, approve)
		if res != nil {
			res.Rev = remote.Rev
		}
		if errors.Is(err, vault.ErrConflict) {
			if tries < 2 {
				e.conflictPause()
				continue
			}
			return res, ErrTooManyConflicts
		}
		return res, err
	}
}

// work is one file to send up or one path to remove from the vault.
type work struct {
	pair   *Pair
	st     *State
	f      Folder
	rel    string
	hash   string // expected content
	size   int64
	mtime  int64
	delete bool
	copyOf string // conflict copy of this path: its marker clears after the commit
}

func (e *Engine) pass(remote *vault.Remote, pairs []Pair, approve map[string]string) (*Result, error) {
	opt := e.Opt.withDefaults()
	res := &Result{Folders: map[string]*FolderStatus{}}
	states := map[string]*State{}
	var todo []*work
	e.wants = e.Vault.Wants(e.now()) // DQ-1
	e.dirOps = nil

	for i := range pairs {
		p := &pairs[i]
		fs := &FolderStatus{ID: p.ID, State: StateOK}
		res.Folders[p.ID] = fs
		if p.Paused {
			fs.State = StatePaused
			continue
		}
		st, err := LoadState(e.StateDir, p.ID)
		if err != nil {
			fs.State, fs.Error = StateError, err.Error()
			continue
		}
		f := e.folder(*p)
		if info, err := f.Stat(""); err != nil || !info.Dir {
			fs.State = StateMissing
			continue
		}
		// VD-1 for the client: a vault with no manifest is empty, never
		// "everything was deleted". If this folder was synced before,
		// the vault was reset (or is being rebuilt): stop and ask.
		if !remote.Exists && st.synced() {
			fs.State = StateReset
			continue
		}
		states[p.ID] = st
		w, err := e.planFolder(p, f, st, remote, approve[p.ID], opt, res, fs)
		if err != nil {
			fs.State, fs.Error = StateError, err.Error()
		}
		if err := st.Save(e.StateDir, p.ID); err != nil {
			fs.State, fs.Error = StateError, err.Error()
			continue
		}
		todo = append(todo, w...)
	}

	if (len(todo) > 0 || len(e.dirOps) > 0) && !remote.Exists && e.CanCreate != nil {
		if err := e.CanCreate(); err != nil {
			return res, err
		}
	}
	if err := e.commit(remote, todo, opt, res); err != nil {
		return res, err
	}
	for id, st := range states {
		if err := st.Save(e.StateDir, id); err != nil {
			res.Folders[id].State, res.Folders[id].Error = StateError, err.Error()
		}
		if res.Folders[id].State == StateOK || res.Folders[id].State == StateHeld {
			res.Folders[id].LastSync = e.now()
		}
	}
	return res, nil
}

func under(paths []string, rel string) bool {
	for _, u := range paths {
		if rel == u || strings.HasPrefix(rel, u+"/") {
			return true
		}
	}
	return false
}

// planFolder applies the cloud's changes to one folder and returns the
// uploads and vault removals it needs.
func (e *Engine) planFolder(p *Pair, f Folder, st *State, remote *vault.Remote, approved string, opt Options, res *Result, fs *FolderStatus) ([]*work, error) {
	sc, err := scan(f, st, e.now(), opt.StableAfter)
	if err != nil {
		return nil, err
	}
	if sc.busy {
		res.Busy = true
	}
	fs.Skipped = append(fs.Skipped, sc.unread...)
	lib := map[string]bool{}
	if !p.Libraries {
		for rel := range sc.files {
			if LibraryRel(rel) {
				delete(sc.files, rel)
				lib[rel] = true
			}
		}
		for rel := range st.Files {
			if LibraryRel(rel) {
				delete(st.Files, rel) // forgotten, never an action
			}
		}
	}

	// The cloud side of this folder, as relative paths.
	prefix := p.Remote + "/"
	cloud := map[string]vault.Entry{}
	cloudFold := map[string]string{}
	for full, ent := range remote.Files {
		if !strings.HasPrefix(full, prefix) {
			continue
		}
		rel := full[len(prefix):]
		if ignoredRel(rel) {
			continue // a lock file (or one inside a folder the scan skips): never mirrored, never deleted
		}
		if !p.Libraries && LibraryRel(rel) {
			lib[rel] = true
			continue // LIB-1: left in orOS, not downloaded, not deleted
		}
		if !RelOK(rel, goos) {
			fs.Skipped = append(fs.Skipped, rel)
			continue
		}
		if caseFolds(goos) {
			k := strings.ToLower(rel)
			if other, ok := cloudFold[k]; ok {
				// Two cloud files that are one file here: keep the
				// first (sorted), skip the other.
				keep, skip := other, rel
				if rel < other {
					keep, skip = rel, other
					cloud[keep] = ent
					delete(cloud, skip)
					cloudFold[k] = keep
				}
				fs.Skipped = append(fs.Skipped, skip)
				continue
			}
			cloudFold[k] = rel
		}
		cloud[rel] = ent
	}

	for rel := range lib {
		fs.LibraryOnly = append(fs.LibraryOnly, rel)
	}
	sort.Strings(fs.LibraryOnly)
	if len(fs.LibraryOnly) > MaxHeldList {
		fs.LibraryOnly = fs.LibraryOnly[:MaxHeldList]
	}

	all := map[string]bool{}
	for rel := range sc.files {
		all[rel] = true
	}
	for rel := range cloud {
		all[rel] = true
	}
	for rel := range st.Files {
		all[rel] = true
	}
	rels := make([]string, 0, len(all))
	for rel := range all {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	type step struct {
		rel string
		act Action
		lf  *localFile
		ent vault.Entry
	}
	var steps []step
	var dels []HeldDelete
	for _, rel := range rels {
		lf := sc.files[rel]
		if lf != nil && lf.Unknown {
			continue
		}
		if lf == nil && under(sc.unread, rel) {
			continue // an unreadable folder is not a deleted one
		}
		ent, inCloud := cloud[rel]
		if !inCloud && skippedHere(fs.Skipped, rel) {
			continue
		}
		local, rem, base := "", "", ""
		if lf != nil {
			local = lf.Hash
		}
		if inCloud {
			rem = ent.H
		}
		if r := st.Files[rel]; r != nil {
			base = r.Base
		}
		act := decide(base, local, rem)
		if act == Same {
			if local == "" {
				delete(st.Files, rel)
			} else {
				st.Files[rel] = &Record{Size: lf.Size, MTime: lf.MTime, Local: local, Base: local}
			}
			delete(st.Conflicts, rel)
			continue
		}
		if lf != nil {
			// Remember the hash, so an unchanged file is not read again.
			r := st.Files[rel]
			if r == nil {
				r = &Record{}
				st.Files[rel] = r
			}
			r.Size, r.MTime, r.Local = lf.Size, lf.MTime, lf.Hash
		}
		if act == DeleteLocal || act == DeleteRemote {
			in := "here"
			if act == DeleteLocal {
				in = "oros"
			}
			dels = append(dels, HeldDelete{Path: rel, In: in})
		}
		steps = append(steps, step{rel, act, lf, ent})
	}

	held := false
	if len(dels) > opt.MaxDeletes {
		sort.Slice(dels, func(i, j int) bool { return dels[i].Path < dels[j].Path })
		sig := heldSig(dels)
		if approved != sig {
			held = true
			fs.State, fs.HeldDeletes, fs.HeldSig = StateHeld, len(dels), sig
			fs.Held = dels[:min(len(dels), MaxHeldList)]
		}
	}

	var todo []*work
	for _, s := range steps {
		switch s.act {
		case Download:
			if other, ok := sc.fold[strings.ToLower(s.rel)]; ok && caseFolds(goos) && other != s.rel {
				fs.Skipped = append(fs.Skipped, s.rel)
				continue
			}
			if err := e.download(f, st, s.rel, s.ent, s.lf); err != nil {
				res.Failed++
				e.log("error", p.Name(), s.rel, err.Error())
				continue
			}
			res.Downloaded++
			e.log("download", p.Name(), s.rel, "")
		case DeleteLocal:
			if held {
				continue
			}
			if err := e.removeLocal(f, s.rel, s.lf); err != nil {
				res.Failed++
				e.log("error", p.Name(), s.rel, err.Error())
				continue
			}
			delete(st.Files, s.rel)
			res.DeletedLocal++
			e.log("delete-local", p.Name(), s.rel, "")
		case DeleteRemote:
			if held {
				continue
			}
			todo = append(todo, &work{pair: p, st: st, rel: s.rel, delete: true})
		case Upload:
			if s.lf.Size > opt.MaxFileSize {
				fs.LocalOnly = append(fs.LocalOnly, s.rel)
				continue
			}
			if wait := e.churnWait(p.Remote+"/"+s.rel, !e.wants[p.Remote+"/"+s.rel] && s.ent.H != "" && s.lf.Size <= opt.ChurnMax, opt); wait > 0 {
				if res.Later == 0 || wait < res.Later {
					res.Later = wait
				}
				continue
			}
			todo = append(todo, &work{pair: p, st: st, f: f, rel: s.rel, hash: s.lf.Hash, size: s.lf.Size, mtime: s.lf.MTime})
		case Conflict:
			if s.lf.Size > opt.MaxFileSize {
				fs.LocalOnly = append(fs.LocalOnly, s.rel)
				continue
			}
			w, err := e.conflictCopy(p, f, st, s.rel, s.ent, sc, cloud)
			if err != nil {
				res.Failed++
				e.log("error", p.Name(), s.rel, err.Error())
				continue
			}
			res.Conflicts++
			if w != nil {
				todo = append(todo, w)
			}
			todo = append(todo, &work{pair: p, st: st, f: f, rel: s.rel, hash: s.lf.Hash, size: s.lf.Size, mtime: s.lf.MTime})
		}
	}
	for rel, r := range st.Files {
		if r.Base == "" && sc.files[rel] == nil {
			delete(st.Files, rel)
		}
	}
	e.planDirs(p, f, st, remote, sc, cloud, todo, held, fs)
	fs.Files = len(sc.files)
	return todo, nil
}

// ignoredRel: any segment is an ignored name. The scan skips ignored
// folders whole, so a cloud file inside one must be skipped too, or it
// would look deleted here right after its download.
func ignoredRel(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if Ignored(seg) {
			return true
		}
	}
	return false
}

func skippedHere(skipped []string, rel string) bool {
	for _, s := range skipped {
		if s == rel {
			return true
		}
	}
	return false
}

var errChanged = errors.New("changed on this computer while syncing; will sync next time")

// unchanged: the file is still what the scan saw (VD-4: a local change
// made during the pass is never overwritten or removed).
func unchanged(f Folder, rel string, lf *localFile) bool {
	fi, err := f.Stat(rel)
	if lf == nil {
		return isNotExist(err)
	}
	return err == nil && fi.Regular && fi.Size == lf.Size && fi.MTime == lf.MTime
}

func (e *Engine) download(f Folder, st *State, rel string, ent vault.Entry, lf *localFile) error {
	plain, err := e.Vault.Download(ent)
	if err != nil {
		return err
	}
	if !unchanged(f, rel, lf) {
		return errChanged
	}
	fi, err := f.Write(rel, plain)
	if err != nil {
		return err
	}
	// The record makes the next scan see the engine's own write as
	// already synced.
	st.Files[rel] = &Record{Size: fi.Size, MTime: fi.MTime, Local: ent.H, Base: ent.H}
	return nil
}

func (e *Engine) removeLocal(f Folder, rel string, lf *localFile) error {
	if !unchanged(f, rel, lf) {
		return errChanged
	}
	return f.Remove(rel)
}

// conflictCopy writes the cloud's version beside the local file, once
// per cloud version, and returns the upload of the copy (its object is
// already in the vault, so only the manifest entry goes up).
func (e *Engine) conflictCopy(p *Pair, f Folder, st *State, rel string, ent vault.Entry, sc *scanResult, cloud map[string]vault.Entry) (*work, error) {
	if st.Conflicts[rel] == ent.H {
		return nil, nil
	}
	plain, err := e.Vault.Download(ent)
	if err != nil {
		return nil, err
	}
	now := e.now()
	var crel string
	for n := 0; ; n++ {
		crel = ConflictName(rel, now, n)
		_, inScan := sc.files[crel]
		_, inCloud := cloud[crel]
		_, statErr := f.Stat(crel)
		if !inScan && !inCloud && isNotExist(statErr) {
			break
		}
	}
	fi, err := f.Write(crel, plain)
	if err != nil {
		return nil, err
	}
	rec := &Record{Size: fi.Size, MTime: fi.MTime, Local: ent.H} // no Base: not in the cloud under this name yet
	st.Files[crel] = rec
	st.Conflicts[rel] = ent.H
	e.log("conflict-copy", p.Name(), crel, rel)
	return &work{pair: p, st: st, f: f, rel: crel, hash: ent.H, size: rec.Size, mtime: rec.MTime, copyOf: rel}, nil
}

func mimeOf(rel string) string {
	t := mime.TypeByExtension(strings.ToLower(path.Ext(rel)))
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	if t == "" {
		return "application/octet-stream"
	}
	return t
}

// commit uploads and removes in batches, one conditional manifest
// write per batch. State is updated only for batches the cloud took.
func (e *Engine) commit(remote *vault.Remote, todo []*work, opt Options, res *Result) error {
	// ORDER-1: deletions first, then the smallest files, so one big or
	// long queue never keeps a small change waiting.
	sort.SliceStable(todo, func(i, j int) bool {
		if todo[i].delete != todo[j].delete {
			return todo[i].delete
		}
		// DQ-1: what orOS asked for goes first, still smallest first.
		if wi, wj := e.wanted(todo[i]), e.wanted(todo[j]); wi != wj {
			return wi
		}
		return todo[i].size < todo[j].size
	})
	start := e.now()
	all := append([]*work{}, todo...)
	var pr Progress
	per := map[string]FolderProgress{}
	var ups []*work // the uploads in the order they go; handled ones are a prefix
	for _, w := range todo {
		if !w.delete {
			ups = append(ups, w)
			pr.Files++
			pr.Bytes += w.size
			f := per[w.pair.ID]
			f.Files++
			f.Bytes += w.size
			per[w.pair.ID] = f
		}
	}
	tell := func(w *work) {
		if w != nil && !w.delete {
			pr.FilesDone++
			pr.BytesDone += w.size
			f := per[w.pair.ID]
			f.FilesDone++
			f.BytesDone += w.size
			per[w.pair.ID] = f
		}
		if e.Progress != nil && pr.Files > 0 {
			out := pr
			out.Folders = make(map[string]FolderProgress, len(per))
			for id, f := range per {
				out.Folders[id] = f
			}
			for _, x := range ups[min(pr.FilesDone, len(ups)):min(pr.FilesDone+vault.QueueNext, len(ups))] {
				out.Next = append(out.Next, QueueItem{Folder: x.pair.ID, Path: x.rel, Size: x.size, Wanted: e.wanted(x)})
			}
			e.Progress(out)
		}
	}
	tell(nil)
	// DIR-M: the folder list goes with the first manifest write, or
	// with one of its own when no file goes.
	var dirs []dirOp
	for _, o := range e.dirOps {
		if o.apply(remote, e.now()) {
			dirs = append(dirs, o)
		}
	}
	for first := true; len(todo) > 0 || (first && len(dirs) > 0); first = false {
		if !first && opt.UploadFor > 0 && e.now().Sub(start) >= opt.UploadFor {
			res.Busy = true // the rest goes in the next pass, after its downloads
			break
		}
		var batch []*work
		var bytes int64
		for len(todo) > 0 && len(batch) < opt.BatchFiles && (len(batch) == 0 || bytes+todo[0].size <= opt.BatchBytes) {
			bytes += todo[0].size
			batch, todo = append(batch, todo[0]), todo[1:]
		}
		var done []*work
		for _, w := range batch {
			full := w.pair.Remote + "/" + w.rel
			if w.delete {
				delete(remote.Files, full)
				done = append(done, w)
				continue
			}
			data, err := readAll(w.f, w.rel)
			if err != nil {
				res.Failed++
				e.log("error", w.pair.Name(), w.rel, err.Error())
				tell(w)
				continue
			}
			if vault.SHA256Hex(data) != w.hash {
				// Changed since the scan. A file rewritten again and
				// again (REAPER's .oros-lock every 60 s) would never
				// get in if only the scanned content could go up, so
				// the content read now goes up, if it is whole: the
				// same size and time before and after the read and
				// not written in the last StableAfter (UP-NOW). The
				// plan still holds: the cloud side is the one this
				// pass read, and a local change only makes the local
				// side newer. A conflict copy (our own write) must
				// still be what we wrote.
				var fi FileInfo
				ok := false
				if w.copyOf == "" {
					data, fi, ok = e.settled(w, opt)
				}
				if !ok {
					res.Busy = true // still being written: next pass
					tell(w)
					continue
				}
				w.hash, w.size, w.mtime = vault.SHA256Hex(data), fi.Size, fi.MTime
			}
			ent, err := e.Vault.Upload(remote, data, mimeOf(w.rel))
			if err != nil {
				return err
			}
			remote.Files[full] = ent
			done = append(done, w)
			tell(w)
		}
		if len(done) == 0 && len(dirs) == 0 {
			continue
		}
		e.noteQueue(remote, ups[min(pr.FilesDone, len(ups)):], all)
		if err := e.Vault.Commit(remote); err != nil {
			return err
		}
		if len(dirs) > 0 {
			e.committedDirs(dirs)
			saved := map[string]bool{}
			for _, o := range dirs {
				if o.st != nil && !saved[o.pair.ID] {
					saved[o.pair.ID] = true
					if err := o.st.Save(e.StateDir, o.pair.ID); err != nil {
						return fmt.Errorf("saving state: %w", err)
					}
				}
			}
			dirs = nil
		}
		for _, w := range done {
			if w.delete {
				delete(w.st.Files, w.rel)
				res.DeletedRemote++
				e.log("delete-remote", w.pair.Name(), w.rel, "")
				continue
			}
			w.st.Files[w.rel] = &Record{Size: w.size, MTime: w.mtime, Local: w.hash, Base: w.hash}
			if e.upAt == nil {
				e.upAt = map[string]time.Time{}
			}
			e.upAt[w.pair.Remote+"/"+w.rel] = e.now()
			if w.copyOf == "" {
				res.Uploaded++
				e.log("upload", w.pair.Name(), w.rel, "")
			}
		}
		saved := map[string]bool{}
		for _, w := range done {
			if w.copyOf == "" {
				delete(w.st.Conflicts, w.rel) // the conflict is over once the local version is up
			}
			if saved[w.pair.ID] {
				continue
			}
			saved[w.pair.ID] = true
			if err := w.st.Save(e.StateDir, w.pair.ID); err != nil {
				return fmt.Errorf("saving state: %w", err)
			}
		}
	}
	return nil
}

// wanted: orOS asked for this upload first (DQ-1).
func (e *Engine) wanted(w *work) bool {
	return !w.delete && e.wants[w.pair.Remote+"/"+w.rel]
}

// noteQueue writes into the manifest about to be committed what each
// computer of this pass still has to send (DQ-1): the uploads not yet
// handled, smallest first as they go. It rides in the commit the pass
// makes anyway, so it never costs a manifest write of its own.
func (e *Engine) noteQueue(remote *vault.Remote, left []*work, all []*work) {
	devs := map[string]*vault.Queue{}
	add := func(w *work) *vault.Queue {
		d := vault.DeviceOf(w.pair.Remote)
		if d == "" {
			return nil
		}
		q := devs[d]
		if q == nil {
			q = &vault.Queue{T: e.now().UnixMilli()}
			devs[d] = q
		}
		return q
	}
	for _, w := range all {
		add(w) // a computer whose queue is now empty says so too
	}
	for _, w := range left {
		q := add(w)
		if q == nil {
			continue
		}
		q.N++
		q.B += w.size
		if len(q.Next) < vault.QueueNext {
			q.Next = append(q.Next, vault.QueueItem{P: w.pair.Remote + "/" + w.rel, S: w.size})
		}
	}
	for d, q := range devs {
		remote.SetQueue(d, *q)
	}
}

// settled reads the file again between two looks at it: the content
// comes back only when both looks agree (size and time), the size is
// what was read and the file has rested for StableAfter, so it is the
// whole file as it stands now and can go up in place of the content
// the scan hashed.
func (e *Engine) settled(w *work, opt Options) ([]byte, FileInfo, bool) {
	before, err := w.f.Stat(w.rel)
	if err != nil || !before.Regular || before.Size > opt.MaxFileSize {
		return nil, before, false
	}
	data, err := readAll(w.f, w.rel)
	if err != nil {
		return nil, before, false
	}
	after, err := w.f.Stat(w.rel)
	if err != nil || after != before || after.Size != int64(len(data)) {
		return nil, after, false
	}
	if age := e.now().Sub(time.Unix(0, after.MTime)); age >= 0 && age < opt.StableAfter {
		return nil, after, false
	}
	return data, after, true
}

// churnWait: how long an upload of full waits (CHURN-1). Only a small
// file that is in the cloud already and that this engine sent up less
// than ChurnEvery ago waits; a new file goes at once.
func (e *Engine) churnWait(full string, inCloud bool, opt Options) time.Duration {
	if !inCloud || opt.ChurnEvery <= 0 {
		return 0
	}
	at, ok := e.upAt[full]
	if !ok {
		return 0
	}
	if since := e.now().Sub(at); since >= 0 && since < opt.ChurnEvery {
		return opt.ChurnEvery - since
	}
	return 0
}

func readAll(f Folder, rel string) ([]byte, error) {
	r, err := f.Open(rel)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
