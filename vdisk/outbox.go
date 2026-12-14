package vdisk

// Write-back (VD-WB, orOS USB Drive study ΔΒ, Chris 2026-12-14): with
// WriteBack set (the Linux folder ~/orOS), the disk keeps working
// without the network. Reads use the last manifest in hand, and a file
// saved while its upload cannot go is kept in the outbox
// (<cache>/outbox: the content and a .json beside it) and shown as
// saved; SendPending sends it when the cloud answers again. Before
// this a save without the network returned an error on close(2) and
// the scratch copy was deleted on release, so the work was lost.
//
// The outbox follows the disk's rules: an outbox file goes up with the
// hash it started from, so a file changed elsewhere meanwhile keeps
// both versions (FILES-V); a newer save of the same file replaces the
// older one in the outbox and keeps its base; a file that can no longer
// take the name (a folder now has it) goes up under a conflict name;
// one saved with another vault key never goes into this vault; nothing
// in the outbox is pruned or cleared with the cache.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/koulaxizis/oros-drive/mirror"
)

// pendingWrite is one file in the outbox.
type pendingWrite struct {
	Path  string `json:"path"`
	Base  string `json:"base,omitempty"` // the vault hash this content started from
	MTime string `json:"mtime"`          // RFC 3339, when it was saved here
	Key   string `json:"key,omitempty"`  // which vault key it was saved under
	id    string
	local string
}

// landed is an outbox file that went up: a writer still holding the
// base it started from continues from the hash that landed.
type landed struct{ base, hash string }

func (d *Disk) outboxDir() string { return filepath.Join(d.CacheDir, "outbox") }

// keyID names the vault key without revealing it.
func (d *Disk) keyID() string {
	if k := d.Vault.Keys(); k != nil {
		return k.ObjectKey(strings.Repeat("0", 64))[:16]
	}
	return ""
}

// loadOutbox reads the outbox once: files saved before a restart are
// shown and sent again. A content file without its .json was never
// queued (the save returned before it was written) and goes.
func (d *Disk) loadOutbox() {
	d.outOnce.Do(func() {
		dir := d.outboxDir()
		ents, _ := os.ReadDir(dir)
		found := map[string]*pendingWrite{}
		named := map[string]bool{}
		for _, e := range ents {
			name := e.Name()
			if !strings.HasSuffix(name, ".json") {
				continue
			}
			id := strings.TrimSuffix(name, ".json")
			b, err := os.ReadFile(filepath.Join(dir, name))
			var pw pendingWrite
			if err != nil || json.Unmarshal(b, &pw) != nil || Clean(pw.Path) == "" {
				continue // unreadable: left where it is, never deleted
			}
			pw.Path, pw.id, pw.local = Clean(pw.Path), id, filepath.Join(dir, id)
			if _, err := os.Stat(pw.local); err != nil {
				continue
			}
			named[id] = true
			if old := found[pw.Path]; old != nil {
				// Two saves of one file (a crash between writing the
				// newer and removing the older): the newer stays, with
				// the older one's base.
				older, newer := old, &pw
				if pw.MTime < old.MTime {
					older, newer = &pw, old
				}
				newer.Base = older.Base
				d.removePending(older)
				delete(named, older.id)
				found[pw.Path] = newer
				continue
			}
			found[pw.Path] = &pw
		}
		for _, e := range ents {
			n := e.Name()
			if !strings.HasSuffix(n, ".json") && !named[n] && !named[strings.TrimSuffix(n, ".part")] {
				os.Remove(filepath.Join(dir, n))
			}
		}
		d.mu.Lock()
		d.pending = found
		d.mu.Unlock()
	})
}

func (d *Disk) removePending(pw *pendingWrite) {
	os.Remove(filepath.Join(d.outboxDir(), pw.id+".json"))
	os.Remove(pw.local)
}

func (d *Disk) pendingInfo(pw *pendingWrite) Info {
	i := Info{Path: pw.Path, Name: path.Base(pw.Path), Cached: true, Pending: true}
	if fi, err := os.Stat(pw.local); err == nil {
		i.Size, i.MTime = fi.Size(), fi.ModTime()
	}
	return i
}

// pendingUnder: an outbox file sits inside folder p (so p is a folder
// here). Call with d.mu held.
func (d *Disk) pendingUnder(p string) bool {
	for q := range d.pending {
		if strings.HasPrefix(q, p+"/") {
			return true
		}
	}
	return false
}

// queueable: the upload failed for a reason that can pass (the network,
// the cloud, a busy manifest), not because of the file or its name.
func queueable(err error) bool {
	for _, e := range []error{ErrBadName, ErrTooBig, ErrIsDir, ErrNotDir} {
		if errors.Is(err, e) {
			return false
		}
	}
	return true
}

// writeBase is the base a write of p goes up with: an outbox file's
// own base while one waits, the hash a sent one landed as for a writer
// that still holds the base it started from.
func (d *Disk) writeBase(p, base string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if pw := d.pending[p]; pw != nil {
		return pw.Base
	}
	if l, ok := d.landed[p]; ok && (base == l.base || base == "") {
		return l.hash
	}
	return base
}

// putBack is Put with WriteBack: up now, or into the outbox.
func (d *Disk) putBack(p, local, base string) (Info, error) {
	d.loadOutbox()
	d.outMu.Lock()
	defer d.outMu.Unlock()
	if q := Clean(p); q != "" {
		p = q
	}
	base = d.writeBase(p, base)
	i, err := d.putNow(p, local, base)
	if err == nil {
		d.mu.Lock()
		pw := d.pending[p]
		delete(d.pending, p)
		delete(d.landed, p)
		d.mu.Unlock()
		if pw != nil {
			d.removePending(pw)
		}
		return i, nil
	}
	if !queueable(err) {
		return i, err
	}
	if _, serr := os.Stat(local); serr != nil {
		return Info{}, serr
	}
	return d.queue(p, local, base)
}

// queue keeps local's content in the outbox for p: the content first,
// then its .json, so a crash in between leaves nothing half-queued.
func (d *Disk) queue(p, local, base string) (Info, error) {
	dir := d.outboxDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Info{}, err
	}
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Info{}, err
	}
	pw := &pendingWrite{Path: p, Base: base, MTime: d.clock().UTC().Format("2006-01-02T15:04:05.000000000Z07:00"),
		Key: d.keyID(), id: hex.EncodeToString(b[:])}
	pw.local = filepath.Join(dir, pw.id)
	if err := copyFile(local, pw.local); err != nil {
		return Info{}, err
	}
	js, _ := json.Marshal(pw)
	meta := filepath.Join(dir, pw.id+".json")
	if err := os.WriteFile(meta+".part", js, 0o600); err != nil {
		os.Remove(pw.local)
		return Info{}, err
	}
	if err := os.Rename(meta+".part", meta); err != nil {
		os.Remove(meta + ".part")
		os.Remove(pw.local)
		return Info{}, err
	}
	d.mu.Lock()
	if d.pending == nil {
		d.pending = map[string]*pendingWrite{}
	}
	old := d.pending[p]
	d.pending[p] = pw
	d.mu.Unlock()
	if old != nil {
		d.removePending(old)
	}
	return d.pendingInfo(pw), nil
}

// movePending gives an outbox file a new name (a rename on this
// device). base is the hash of what the new name held, which the
// rename replaces.
func (d *Disk) movePending(pw *pendingWrite, to, base string) error {
	np := *pw
	np.Path, np.Base = to, base
	js, _ := json.Marshal(&np)
	meta := filepath.Join(d.outboxDir(), pw.id+".json")
	if err := os.WriteFile(meta+".part", js, 0o600); err != nil {
		return err
	}
	if err := os.Rename(meta+".part", meta); err != nil {
		return err
	}
	d.mu.Lock()
	delete(d.pending, pw.Path)
	old := d.pending[to]
	d.pending[to] = &np
	d.mu.Unlock()
	if old != nil {
		d.removePending(old)
	}
	return nil
}

// Pending lists the files waiting in the outbox, oldest first.
func (d *Disk) Pending() []Info {
	if !d.WriteBack {
		return nil
	}
	d.loadOutbox()
	d.mu.Lock()
	list := d.pendingListLocked()
	d.mu.Unlock()
	out := make([]Info, 0, len(list))
	for _, pw := range list {
		out = append(out, d.pendingInfo(pw))
	}
	return out
}

func (d *Disk) pendingListLocked() []*pendingWrite {
	list := make([]*pendingWrite, 0, len(d.pending))
	for _, pw := range d.pending {
		list = append(list, pw)
	}
	sort.Slice(list, func(a, b int) bool { return list[a].MTime < list[b].MTime })
	return list
}

// SendPending sends the outbox, oldest first, and stops at the first
// file that still cannot go (the network is still away). It returns
// how many went and how many wait. One run at a time; a run already
// going returns at once.
func (d *Disk) SendPending() (sent, left int, err error) {
	if !d.WriteBack {
		return 0, 0, nil
	}
	d.loadOutbox()
	if !d.sending.CompareAndSwap(false, true) {
		return 0, 0, nil
	}
	defer d.sending.Store(false)
	d.mu.Lock()
	list := d.pendingListLocked()
	d.mu.Unlock()
	key := d.keyID()
	for n, pw := range list {
		s, e, stop := d.sendOne(pw, key)
		sent += s
		if e != nil {
			err = e
		}
		if stop {
			left += len(list) - n
			break
		}
		left += 1 - s
	}
	return sent, left, err
}

// sendOne sends one outbox file: 1 when it went; stop when the cloud
// still does not answer.
func (d *Disk) sendOne(pw *pendingWrite, key string) (sent int, err error, stop bool) {
	d.outMu.Lock()
	defer d.outMu.Unlock()
	d.mu.Lock()
	cur := d.pending[pw.Path]
	d.mu.Unlock()
	if cur != pw {
		return 0, nil, false // saved again or moved meanwhile: its own turn
	}
	if pw.Key != "" && key != "" && pw.Key != key {
		// Saved under another vault key (another orOS): never into
		// this vault. It stays in the outbox, listed.
		return 0, nil, false
	}
	i, err := d.putNow(pw.Path, pw.local, pw.Base)
	if err != nil && !queueable(err) {
		// The name cannot take it any more (a folder has it now): a
		// conflict copy beside it, never lost.
		i, err = d.putNow(mirror.ConflictName(pw.Path, d.clock(), 0), pw.local, "")
		if err != nil && !queueable(err) {
			return 0, err, false
		}
	}
	if err != nil {
		return 0, err, true
	}
	d.mu.Lock()
	delete(d.pending, pw.Path)
	if d.landed == nil {
		d.landed = map[string]landed{}
	}
	if i.Path == pw.Path {
		d.landed[pw.Path] = landed{base: pw.Base, hash: i.Hash}
	}
	d.mu.Unlock()
	d.removePending(pw)
	return 1, nil, false
}

// Offline reports that the last manifest read failed and the disk is
// showing the copy in hand (WriteBack only).
func (d *Disk) Offline() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.offline
}
