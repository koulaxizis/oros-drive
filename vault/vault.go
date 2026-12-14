package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

// vault.js constants.
const (
	ManifestKey   = "manifest.json"
	KeyFileKey    = "key.json"
	ObjectsPrefix = "objects/"
	// RootPath is the orOS disk mount (fs.js ROOT_PATH). Manifest paths
	// are full paths under it: "/internal/Docs/a.txt".
	RootPath = "/internal"
)

var (
	ErrNoKey    = errors.New("vault key missing")
	ErrMismatch = errors.New("vault object does not match its manifest entry") // VD-H
	ErrMissing  = errors.New("missing vault object")
	ErrManifest = errors.New("bad manifest")
)

// Entry is one manifest file entry. Fields an older orOS may have left
// out stay out (pointers / raw): vault.js treats a missing size as
// "unknown", not as 0, and a re-written entry must not change that.
type Entry struct {
	H    string          `json:"h"`
	S    *int64          `json:"s,omitempty"`
	M    json.RawMessage `json:"m,omitempty"`
	Mime string          `json:"mime,omitempty"`
	V    int             `json:"v,omitempty"` // 1 = LEGACY object (passphrase envelope, objects/<h>)
}

// Size returns the size and whether it is known.
func (e Entry) Size() (int64, bool) {
	if e.S == nil {
		return 0, false
	}
	return *e.S, true
}

// ModTime returns the "m" timestamp (an ISO string in every orOS
// version that wrote one) or the zero time.
func (e Entry) ModTime() time.Time {
	var s string
	if json.Unmarshal(e.M, &s) == nil {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// NewEntry builds an entry the way vault.js pushCloud does.
func NewEntry(plain []byte, mime string, now time.Time) Entry {
	n := int64(len(plain))
	m, _ := json.Marshal(now.UTC().Format("2006-01-02T15:04:05.000Z")) // Date.toISOString()
	if mime == "" {
		mime = "application/octet-stream"
	}
	return Entry{H: SHA256Hex(plain), S: &n, M: m, Mime: mime}
}

// Remote is a fetched cloud manifest.
type Remote struct {
	Exists bool   // false = no manifest: an empty vault (VD-1: deletes nothing)
	Rev    string // Dropbox rev of manifest.json when Exists
	Files  map[string]Entry
	Legacy bool // the manifest itself is the pre-VD-KEY format
	// Dirs (VD-DIR, orOS 2026-11-28) lists folders, empty ones too, with
	// tombstones for deleted ones. nil = the manifest had no "dirs" (an
	// older writer): it says nothing about folders and deletes nothing.
	Dirs map[string]DirEntry
	// Extra keeps top-level manifest fields this version does not know,
	// written back unchanged (a newer orOS added them).
	Extra map[string]json.RawMessage

	hashes map[string]bool // v2 content the manifest references (Upload dedup)
}

// Paths returns the manifest paths, sorted.
func (r *Remote) Paths() []string {
	out := make([]string, 0, len(r.Files))
	for p := range r.Files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Vault is one user's vault: a store and the passphrase that opens it.
type Vault struct {
	Store Store
	Pass  *Passphrase
	keys  *Keys
	now   func() time.Time
}

func New(store Store, pass *Passphrase) *Vault {
	return &Vault{Store: store, Pass: pass, now: time.Now}
}

// WithKeys starts from a vault key kept elsewhere (the OS keychain), so
// the passphrase is not needed for every run. A key that no longer
// opens the manifest is dropped and looked up again, as vault.js does.
func (v *Vault) WithKeys(k *Keys) *Vault { v.keys = k; return v }

// Keys returns the keys in use (nil before LoadKeys).
func (v *Vault) Keys() *Keys { return v.keys }

// LoadKeys = loadVaultKeys. create = true only on a push: an empty
// vault needs no key until something goes into it. A key file made by
// another device first wins (create-only write).
func (v *Vault) LoadKeys(create bool) (*Keys, error) {
	if v.keys != nil {
		return v.keys, nil
	}
	data, _, err := v.Store.Get(KeyFileKey)
	if err != nil {
		return nil, err
	}
	if data != nil {
		if v.Pass == nil {
			return nil, ErrLocked
		}
		k, err := OpenKeyFile(data, v.Pass)
		if err != nil {
			return nil, err
		}
		v.keys = k
		return k, nil
	}
	if !create {
		return nil, nil
	}
	if v.Pass == nil {
		return nil, ErrLocked
	}
	doc, k, err := NewKeyFile(v.Pass)
	if err != nil {
		return nil, err
	}
	if _, err := v.Store.Put(KeyFileKey, doc, CreateOnly); err != nil {
		if errors.Is(err, ErrConflict) {
			return v.LoadKeys(false)
		}
		return nil, err
	}
	v.keys = k
	return k, nil
}

// manifestDoc is the plaintext of a v2 manifest.
type manifestDoc struct {
	Ver   int              `json:"ver"`
	Files map[string]Entry `json:"files"`
}

// ---------- VD-DIR: folders in the manifest ----------
//
// "dirs": { "/internal/A": { "m": iso } } = the folder exists,
// { "m": iso, "x": 1 } = it was deleted (a tombstone). Per path the
// later m wins; the same m keeps the folder. Only a tombstone deletes,
// and only an empty folder; a missing entry or a missing "dirs" deletes
// nothing. Tombstones older than DirGoneAge are dropped on write.

// DirEntry is one folder entry.
type DirEntry struct {
	M string `json:"m"`
	X int    `json:"x,omitempty"`
}

// DirGoneAge is how long a tombstone is kept (vault.js DIR_GONE_MS).
const DirGoneAge = 30 * 24 * time.Hour

// Live: the folder exists (not a tombstone).
func (e DirEntry) Live() bool { return e.X == 0 }

// Time is m as a time (zero when unreadable).
func (e DirEntry) Time() time.Time {
	t, err := time.Parse(time.RFC3339Nano, e.M)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Newer: b replaces a (vault.js dirNewer).
func (b DirEntry) Newer(a DirEntry, aOK bool) bool {
	if !aOK {
		return true
	}
	tb, ta := b.Time(), a.Time()
	return tb.After(ta) || (tb.Equal(ta) && b.Live() && !a.Live())
}

// ISO is t as Date.toISOString writes it.
func ISO(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// LiveDir reports whether the manifest lists p as an existing folder.
func (r *Remote) LiveDir(p string) bool {
	e, ok := r.Dirs[p]
	return ok && e.Live()
}

// SetDir lists p as a folder (live) or a deleted one, stamped now. A
// folder already listed alive is left as it is (no needless write).
func (r *Remote) SetDir(p string, live bool, now time.Time) bool {
	cur, ok := r.Dirs[p]
	if live && ok && cur.Live() {
		return false
	}
	if !live && (!ok || !cur.Live()) {
		return false
	}
	if r.Dirs == nil {
		r.Dirs = map[string]DirEntry{}
	}
	// A new state is always later than the one it replaces (made and
	// deleted within the same millisecond, or a clock behind).
	if ok {
		if next := cur.Time().Add(time.Millisecond); !now.After(next) {
			now = next
		}
	}
	e := DirEntry{M: ISO(now)}
	if !live {
		e.X = 1
	}
	r.Dirs[p] = e
	return true
}

// CopyDirs returns a copy of the folder list (nil stays nil).
func (r *Remote) CopyDirs() map[string]DirEntry {
	if r.Dirs == nil {
		return nil
	}
	out := make(map[string]DirEntry, len(r.Dirs))
	for p, e := range r.Dirs {
		out[p] = e
	}
	return out
}

func cleanDirs(raw json.RawMessage) map[string]DirEntry {
	if len(raw) == 0 {
		return nil
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(raw, &in) != nil || in == nil {
		return nil
	}
	out := map[string]DirEntry{}
	for p, v := range in {
		var e struct {
			M *string         `json:"m"`
			X json.RawMessage `json:"x"`
		}
		if CheckPath(p) != nil || json.Unmarshal(v, &e) != nil || e.M == nil {
			continue
		}
		d := DirEntry{M: *e.M}
		if x := string(e.X); x != "" && x != "0" && x != "null" && x != "false" {
			d.X = 1
		}
		out[p] = d
	}
	return out
}

// openManifest: first byte "{" = LEGACY (passphrase-sealed JSON text,
// { ver:1, files }); 0x02 = v2 sealed with the vault key.
// The plaintext of a v2 manifest comes back too (for dirs and extras).
func (v *Vault) openManifest(buf []byte) (map[string]Entry, bool, []byte, error) {
	if isLegacyManifest(buf) {
		if v.Pass == nil {
			return nil, true, nil, ErrLocked
		}
		plain, err := v.Pass.OpenJSON(buf)
		if err != nil {
			return nil, true, nil, err
		}
		var m manifestDoc
		if err := json.Unmarshal(plain, &m); err != nil || m.Ver != 1 || m.Files == nil {
			return nil, true, nil, ErrManifest
		}
		files := map[string]Entry{}
		for p, e := range m.Files {
			if e.H != "" {
				e.V = 1
				files[p] = e
			}
		}
		return files, true, nil, nil
	}
	retried := false
	for {
		k, err := v.LoadKeys(false)
		if err == nil && k == nil {
			err = ErrNoKey
		}
		var plain []byte
		if err == nil {
			plain, err = k.Open(buf)
		}
		if err != nil {
			// A key cached from before the cloud vault was wiped and
			// rebuilt elsewhere cannot open the new manifest: forget
			// it, fetch the current key once, try again.
			if !retried && v.keys != nil {
				v.keys, retried = nil, true
				continue
			}
			return nil, false, nil, err
		}
		var m manifestDoc
		if err := json.Unmarshal(plain, &m); err != nil || m.Ver != 2 || m.Files == nil {
			return nil, false, nil, ErrManifest
		}
		return m.Files, false, plain, nil
	}
}

// docMore reads "dirs" and the fields this version does not know from
// a v2 manifest's plaintext.
func docMore(plain []byte) (map[string]DirEntry, map[string]json.RawMessage) {
	var all map[string]json.RawMessage
	if json.Unmarshal(plain, &all) != nil {
		return nil, nil
	}
	dirs := cleanDirs(all["dirs"])
	var extra map[string]json.RawMessage
	for k, raw := range all {
		if k == "ver" || k == "files" || k == "dirs" {
			continue
		}
		if extra == nil {
			extra = map[string]json.RawMessage{}
		}
		extra[k] = raw
	}
	return dirs, extra
}

// FetchManifest reads the cloud manifest. A missing manifest is an
// empty vault, never "everything was deleted" (VD-1).
func (v *Vault) FetchManifest() (*Remote, error) {
	buf, rev, err := v.Store.Get(ManifestKey)
	if err != nil {
		return nil, err
	}
	if buf == nil {
		return &Remote{Files: map[string]Entry{}}, nil
	}
	files, legacy, plain, err := v.openManifest(buf)
	if err != nil {
		return nil, err
	}
	r := &Remote{Exists: true, Rev: rev, Files: files, Legacy: legacy}
	if plain != nil {
		r.Dirs, r.Extra = docMore(plain)
	}
	return r, nil
}

// Download returns a file's plaintext. It is accepted only when it
// hashes to the entry's h (VD-H): AES-GCM proves the object was sealed
// with the vault key, not which file it is.
func (v *Vault) Download(e Entry) ([]byte, error) {
	var plain []byte
	if e.V == 1 {
		buf, _, err := v.Store.Get(ObjectsPrefix + e.H)
		if err != nil {
			return nil, err
		}
		if buf == nil {
			return nil, ErrMissing
		}
		if v.Pass == nil {
			return nil, ErrLocked
		}
		if plain, err = v.Pass.OpenLegacyBytes(buf); err != nil {
			return nil, err
		}
	} else {
		k, err := v.LoadKeys(false)
		if err != nil {
			return nil, err
		}
		if k == nil {
			return nil, ErrNoKey
		}
		buf, _, err := v.Store.Get(k.ObjectKey(e.H))
		if err != nil {
			return nil, err
		}
		if buf == nil {
			return nil, ErrMissing
		}
		if plain, err = k.Open(buf); err != nil {
			return nil, err
		}
	}
	if SHA256Hex(plain) != e.H {
		return nil, ErrMismatch
	}
	return plain, nil
}

// objectStored: the manifest says this content is stored AND one
// existence probe confirms it (vault.js objectStored).
func (v *Vault) objectStored(k *Keys, hash string, cloudHashes map[string]bool) bool {
	if !cloudHashes[hash] {
		return false
	}
	_, ok, err := v.Store.Rev(k.ObjectKey(hash))
	return err == nil && ok
}

// File is content to put into the vault at a manifest path.
type File struct {
	Data []byte
	Mime string
}

// PutFiles adds or replaces files (and removes the paths in del) in one
// manifest write, conditional on the revision just read; a refused
// write starts over, at most twice (MAX_SYNC_TRIES), like vault.js.
// The mirror engine does not use it (it must not overwrite a newer
// cloud entry blindly); it uses Upload + Commit and re-decides on a
// conflict. PutFiles serves tests and the interop harness.
func (v *Vault) PutFiles(files map[string]File, del []string) error {
	for path := range files {
		if err := CheckPath(path); err != nil {
			return err
		}
	}
	for tries := 0; ; tries++ {
		err := v.putOnce(files, del)
		if errors.Is(err, ErrConflict) && tries < 2 {
			continue
		}
		return err
	}
}

func (v *Vault) putOnce(files map[string]File, del []string) error {
	remote, err := v.FetchManifest()
	if err != nil {
		return err
	}
	if !remote.Exists {
		v.keys = nil // VD-KEY: a cached key may have no key file any more
	}
	if _, err := v.LoadKeys(true); err != nil {
		return err
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		e, err := v.Upload(remote, files[p].Data, files[p].Mime)
		if err != nil {
			return err
		}
		remote.Files[p] = e
	}
	for _, p := range del {
		delete(remote.Files, p)
	}
	return v.Commit(remote)
}

// Upload stores plain as a vault object and returns its manifest
// entry. Content the manifest already references, whose object one
// probe finds, is not sent again (vault.js objectStored). The entry
// still has to be committed with the manifest.
func (v *Vault) Upload(remote *Remote, plain []byte, mime string) (Entry, error) {
	return v.upload(remote, plain, mime, func(k *Keys) []byte { return k.Seal(plain) })
}

// UploadOwned is Upload for content the caller hands over: the plain
// text lies at buf[SealHead:SealHead+n] (ReadOwned) and is sealed where
// it lies (SealInPlace), so a big file takes its size in memory once,
// not twice. buf holds the sealed object afterwards, not the content.
func (v *Vault) UploadOwned(remote *Remote, buf []byte, n int, mime string) (Entry, error) {
	if n < 0 || cap(buf) < SealHead+n+SealTail {
		return Entry{}, errors.New("vault: no room to seal in place")
	}
	plain := buf[SealHead : SealHead+n]
	return v.upload(remote, plain, mime, func(k *Keys) []byte { return k.SealInPlace(buf, n) })
}

func (v *Vault) upload(remote *Remote, plain []byte, mime string, seal func(*Keys) []byte) (Entry, error) {
	k, err := v.LoadKeys(false)
	if err != nil {
		return Entry{}, err
	}
	if k == nil {
		return Entry{}, ErrNoKey
	}
	if remote.hashes == nil {
		remote.hashes = map[string]bool{}
		for _, e := range remote.Files {
			if e.V != 1 {
				remote.hashes[e.H] = true
			}
		}
	}
	e := NewEntry(plain, mime, v.now()) // before the seal: it may use plain's memory
	if !v.objectStored(k, e.H, remote.hashes) {
		if _, err := v.Store.Put(k.ObjectKey(e.H), seal(k), Overwrite); err != nil {
			return Entry{}, err
		}
	}
	remote.hashes[e.H] = true
	return e, nil
}

// ReadOwned reads a file into a buffer with room to seal it in place
// (UploadOwned). A file that is not the size it was a moment ago when
// the read ends (still being written) is an error.
func ReadOwned(name string) (buf []byte, n int, err error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := fi.Size()
	if size < 0 || size > math.MaxInt-SealHead-SealTail {
		return nil, 0, errors.New("vault: file too big")
	}
	n = int(size)
	buf = make([]byte, SealHead+n, SealHead+n+SealTail)
	if _, err := io.ReadFull(f, buf[SealHead:]); err != nil {
		return nil, 0, fmt.Errorf("vault: %s changed while read: %w", name, err)
	}
	var one [1]byte
	if m, _ := f.Read(one[:]); m > 0 {
		return nil, 0, fmt.Errorf("vault: %s grew while read", name)
	}
	return buf, n, nil
}

// Commit writes remote.Files as the cloud manifest, only if the cloud
// manifest is still the revision remote was read at (create-only when
// there was none). A refused write returns ErrConflict: the caller
// reads the manifest again and re-decides, it never overwrites. On
// success remote carries the new revision, so the next batch can be
// committed on top of it.
func (v *Vault) Commit(remote *Remote) error {
	k, err := v.LoadKeys(false)
	if err != nil {
		return err
	}
	if k == nil {
		return ErrNoKey
	}
	rev, err := v.writeManifest(k, remote)
	if err != nil {
		return err
	}
	remote.Exists, remote.Rev, remote.Legacy = true, rev, false
	return nil
}

func (v *Vault) writeManifest(k *Keys, remote *Remote) (string, error) {
	plain, err := manifestPlain(remote, v.now())
	if err != nil {
		return "", err
	}
	mode := CreateOnly
	if remote.Exists {
		mode = UpdateRev(remote.Rev)
	}
	return v.Store.Put(ManifestKey, k.Seal(plain), mode)
}

// manifestPlain is the v2 manifest JSON: the fields a newer writer
// added first (as vault.js keeps them), then ver, files and dirs (with
// expired tombstones dropped; no "dirs" when the list is nil, so an
// older manifest is not given one by a device that has none to add).
func manifestPlain(remote *Remote, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	marshal := func(v any) ([]byte, error) {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false) // JSON.stringify does not escape <, >, &
		if err := enc.Encode(v); err != nil {
			return nil, err
		}
		return bytes.TrimRight(b.Bytes(), "\n"), nil
	}
	buf.WriteByte('{')
	keys := make([]string, 0, len(remote.Extra))
	for k := range remote.Extra {
		if k != "ver" && k != "files" && k != "dirs" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		kb, _ := marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(remote.Extra[k])
		buf.WriteByte(',')
	}
	files, err := marshal(remote.Files)
	if err != nil {
		return nil, err
	}
	buf.WriteString(`"ver":2,"files":`)
	buf.Write(files)
	if remote.Dirs != nil {
		dirs := map[string]DirEntry{}
		for p, e := range remote.Dirs {
			if !e.Live() && now.Sub(e.Time()) > DirGoneAge {
				continue
			}
			dirs[p] = e
		}
		db, err := marshal(dirs)
		if err != nil {
			return nil, err
		}
		buf.WriteString(`,"dirs":`)
		buf.Write(db)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// CheckPath accepts only the form fs.js accepts: "/internal/a/b".
func CheckPath(p string) error {
	if !strings.HasPrefix(p, RootPath+"/") {
		return fmt.Errorf("path %q is not under %s", p, RootPath)
	}
	for _, seg := range strings.Split(p[len(RootPath)+1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("bad path %q", p)
		}
	}
	return nil
}

// DiskPath turns a user path ("Docs/a.txt", "/Docs/a.txt") into a
// manifest path ("/internal/Docs/a.txt"). An empty path is the root; a
// path that already starts with "/internal/" is kept as it is.
func DiskPath(user string) string {
	if user == RootPath || strings.HasPrefix(user, RootPath+"/") {
		return strings.TrimRight(user, "/")
	}
	user = strings.Trim(user, "/")
	if user == "" {
		return RootPath
	}
	return RootPath + "/" + user
}

// UserPath is the reverse of DiskPath, for display.
func UserPath(disk string) string {
	return strings.TrimPrefix(strings.TrimPrefix(disk, RootPath), "/")
}
