// Package backup keeps dated copies of folders of this computer on a
// disk plugged into it (BACKUP-1, orOS "Back up to a disk", Chris
// 2026-12-19). It never touches the folders it copies and never
// changes the vault: the copies are plain files on the disk, readable
// without orOS Drive.
//
// Layout on the disk:
//
//	<Dest>/orOS backup/disk.json                 which disk this is (Prepare)
//	<Dest>/orOS backup/<device>/<YYYY-MM-DD_HHMMSS>/<label>/...
//	<Dest>/orOS backup/<device>/<YYYY-MM-DD_HHMMSS>/backup.json
//
// Rules:
//   - backup.json is written last (after the files reach the disk); a
//     snapshot folder without it is unfinished, is never listed or
//     restored from, and the next run removes it.
//   - A file whose size and time match the last complete snapshot is a
//     hard link to its copy there where the disk allows links, so an
//     unchanged file takes its space once; elsewhere it is copied.
//   - A run copies only into a new snapshot folder. The only things it
//     ever deletes are unfinished snapshot folders and complete ones
//     beyond the newest Keep, all inside <Dest>/orOS backup/<device>.
//   - The disk is recognised by disk.json, so a disk that is not
//     plugged in (an empty mount point, another disk in the same
//     drive letter) is never written to.
//   - Restore copies next to the original under a new name and never
//     over anything (O_EXCL).
//   - CHECK-1 (orOS Soffitta round 2, Chris 2026-12-25): before
//     backup.json is written, every copy is read back from the disk and
//     compared with what was written (size and SHA-256; a link: its
//     size). A copy that does not match is listed (Result.Bad) and is
//     never linked to, so the next run copies it again.
//   - SKIP-CACHE (same round, off by default, Job.SkipCache): folders
//     named like caches (CacheDir) are left out; they are rebuilt by
//     the programs that made them.
package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/koulaxizis/oros-drive/mirror"
)

const (
	// Root is the folder made in the chosen place on the disk.
	Root = "orOS backup"
	// MarkerName names the disk (Prepare); without it nothing is written.
	MarkerName = "disk.json"
	// ManifestName marks a complete snapshot.
	ManifestName = "backup.json"
	// DefaultKeep is how many complete snapshots stay.
	DefaultKeep = 7
	// MaxKeep bounds Keep.
	MaxKeep = 100
	// Reserve is the space a run always leaves free on the disk.
	Reserve = 512 << 20
	// nameLayout is a snapshot folder's name (local time).
	nameLayout = "2006-01-02_150405"
)

var (
	// ErrNotHere: the disk is not plugged in (or is another disk).
	ErrNotHere = errors.New("backup-not-here")
	// ErrNoRoom: the disk would have less than Reserve free.
	ErrNoRoom = errors.New("backup-no-room")
	// ErrNoSnapshot: no complete snapshot by that name.
	ErrNoSnapshot = errors.New("backup-no-snapshot")
)

// snapName matches snapshot folders; nothing else in a device folder
// is ever removed.
var snapName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}(-\d{1,3})?$`)

// Source is one folder to copy; Label is its folder in a snapshot.
type Source struct {
	Label string `json:"label"`
	Dir   string `json:"dir"`
}

// Job is one backup target.
type Job struct {
	Dest    string // the folder chosen on the disk
	DiskID  string // from Prepare
	Device  string // this computer's name (config.CleanName)
	Sources []Source
	Keep    int // complete snapshots kept; 0 = DefaultKeep
	// SkipCache leaves out folders named like caches (CacheDir).
	SkipCache bool
}

// cacheNames are folder names that hold what a program rebuilds.
var cacheNames = map[string]bool{"cache": true, ".cache": true, "node_modules": true, "__pycache__": true, ".tmp": true}

// CacheDir reports whether a folder name is a cache (SKIP-CACHE);
// the case is ignored ("Cache" too).
func CacheDir(name string) bool { return cacheNames[strings.ToLower(name)] }

// Entry is one copied file in a manifest.
type Entry struct {
	F string `json:"f"` // the Source label
	P string `json:"p"` // path inside the source, with /
	S int64  `json:"s"` // size
	M int64  `json:"m"` // modification time (unix ns); 0 = it changed while copied
}

// Manifest is backup.json.
type Manifest struct {
	V       int       `json:"v"`
	Device  string    `json:"device"`
	When    time.Time `json:"when"`
	Folders []Source  `json:"folders"`
	Files   []Entry   `json:"files"`
	Bytes   int64     `json:"bytes"`
	Skipped []string  `json:"skipped,omitempty"` // label/path that could not be read
	Bad     []string  `json:"bad,omitempty"`     // label/path whose copy did not match (CHECK-1)
}

// Snapshot is a complete snapshot as the page lists it.
type Snapshot struct {
	Name    string    `json:"name"`
	When    time.Time `json:"when"`
	Files   int       `json:"files"`
	Bytes   int64     `json:"bytes"`
	Folders []Source  `json:"folders"`
	Skipped int       `json:"skipped,omitempty"`
}

// Progress is reported while a run copies.
type Progress struct {
	Files  int    `json:"files"`  // files done
	Bytes  int64  `json:"bytes"`  // bytes done (copied or linked)
	Copied int64  `json:"copied"` // bytes actually written
	Folder string `json:"folder"` // label being copied
	// Checking: the copies are being read back (CHECK-1); Checked of
	// them so far.
	Checking bool `json:"checking,omitempty"`
	Checked  int  `json:"checked,omitempty"`
}

// Result is a finished run.
type Result struct {
	Snapshot string   `json:"snapshot"`
	Files    int      `json:"files"`
	Linked   int      `json:"linked"`
	Bytes    int64    `json:"bytes"`
	Copied   int64    `json:"copied"`
	Skipped  []string `json:"skipped,omitempty"`
	Removed  []string `json:"removed,omitempty"` // old snapshots beyond Keep
	Checked  int      `json:"checked"`           // copies read back and found whole
	Bad      []string `json:"bad,omitempty"`     // copies that did not match
	Caches   int      `json:"caches,omitempty"`  // cache folders left out
}

// Options tune a run (tests).
type Options struct {
	Progress func(Progress)
	Now      func() time.Time
}

// freeSpace and flush are per system (free_*.go, sync_*.go); tests
// replace freeSpace.
var freeSpace = diskFree

// beforeCheck runs between the flush and the read-back (tests spoil a
// copy there).
var beforeCheck = func(snap string) {}

func rootOf(dest string) string { return filepath.Join(dest, Root) }

// DeviceDir is where this computer's snapshots live.
func DeviceDir(dest, device string) string { return filepath.Join(rootOf(dest), device) }

type marker struct {
	ID string `json:"id"`
}

// Prepare checks the chosen folder and marks the disk, returning its
// id (an existing mark is kept, so a second computer or a new setting
// on the same disk shares it).
func Prepare(dest string) (string, error) {
	if !filepath.IsAbs(dest) {
		return "", errors.New("choose a full folder path")
	}
	info, err := os.Stat(dest)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder (is the disk plugged in?)", dest)
	}
	if id := readMarker(dest); id != "" {
		return id, nil
	}
	if err := os.MkdirAll(rootOf(dest), 0o755); err != nil {
		return "", err
	}
	var b [12]byte
	rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	j, _ := json.Marshal(marker{ID: id})
	p := filepath.Join(rootOf(dest), MarkerName)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, j, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return id, nil
}

func readMarker(dest string) string {
	b, err := os.ReadFile(filepath.Join(rootOf(dest), MarkerName))
	if err != nil {
		return ""
	}
	var m marker
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return m.ID
}

// Here reports whether the disk with this id is plugged in at dest.
func Here(dest, id string) bool {
	return id != "" && filepath.IsAbs(dest) && readMarker(dest) == id
}

func inside(a, b string) bool {
	rel, err := filepath.Rel(b, a)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// Check validates a job's folders without touching the disk: every
// source is a folder, labels are distinct names, and the backup folder
// is neither inside a source nor holds one.
func Check(j Job) error {
	if !filepath.IsAbs(j.Dest) {
		return errors.New("choose a full folder path for the backup")
	}
	if j.Device == "" || !mirror.LocalNameOK(j.Device, "windows") {
		return errors.New("this computer's name cannot be a folder name")
	}
	if len(j.Sources) == 0 {
		return errors.New("choose at least one folder to back up")
	}
	if j.Keep < 0 || j.Keep > MaxKeep {
		return fmt.Errorf("keep 1 to %d copies", MaxKeep)
	}
	root := rootOf(filepath.Clean(j.Dest))
	seen := map[string]bool{}
	for _, s := range j.Sources {
		if !filepath.IsAbs(s.Dir) {
			return fmt.Errorf("%s is not a full path", s.Dir)
		}
		l := strings.ToLower(s.Label)
		if s.Label == "" || !mirror.LocalNameOK(s.Label, "windows") || seen[l] || l == strings.ToLower(ManifestName) {
			return fmt.Errorf("%q cannot name a folder in the backup", s.Label)
		}
		seen[l] = true
		dir := filepath.Clean(s.Dir)
		if inside(root, dir) || inside(dir, root) {
			return fmt.Errorf("the backup folder and %s overlap; choose a folder on another disk", dir)
		}
	}
	return nil
}

// Labels names folders for a snapshot: the folder's own name, "Name 2"
// for a second one with the same name. The same list gives the same
// labels, so unchanged files keep linking to the last snapshot.
func Labels(dirs []string) []Source {
	out := make([]Source, 0, len(dirs))
	used := map[string]bool{}
	for _, d := range dirs {
		base := cleanLabel(filepath.Base(filepath.Clean(d)))
		if base == "" {
			base = "Folder"
		}
		l := base
		for n := 2; used[strings.ToLower(l)] || strings.EqualFold(l, ManifestName); n++ {
			l = fmt.Sprintf("%s %d", base, n)
		}
		used[strings.ToLower(l)] = true
		out = append(out, Source{Label: l, Dir: d})
	}
	return out
}

func cleanLabel(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\<>:"|?*`, r) {
			return -1
		}
		return r
	}, s)
	return strings.Trim(strings.TrimSpace(s), ". ")
}

// complete lists the device folder's complete snapshots, oldest first,
// and its unfinished ones.
func scan(devDir string) (done []string, unfinished []string, err error) {
	ents, err := os.ReadDir(devDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range ents {
		if !e.IsDir() || !snapName.MatchString(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(devDir, e.Name(), ManifestName)); err == nil {
			done = append(done, e.Name())
		} else if errors.Is(err, fs.ErrNotExist) {
			unfinished = append(unfinished, e.Name())
		}
	}
	sort.Strings(done)
	return done, unfinished, nil
}

func readManifest(snapDir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(snapDir, ManifestName))
	if err != nil {
		return nil, err
	}
	m := &Manifest{}
	if err := json.Unmarshal(b, m); err != nil {
		return nil, err
	}
	return m, nil
}

// List returns the complete snapshots of this computer, newest first.
func List(dest, diskID, device string) ([]Snapshot, error) {
	if !Here(dest, diskID) {
		return nil, ErrNotHere
	}
	devDir := DeviceDir(dest, device)
	done, _, err := scan(devDir)
	if err != nil {
		return nil, err
	}
	out := []Snapshot{}
	for i := len(done) - 1; i >= 0; i-- {
		m, err := readManifest(filepath.Join(devDir, done[i]))
		if err != nil {
			continue
		}
		out = append(out, Snapshot{Name: done[i], When: m.When, Files: len(m.Files), Bytes: m.Bytes, Folders: m.Folders, Skipped: len(m.Skipped)})
	}
	return out, nil
}

// Run makes one new snapshot. A run that does not finish (stopped,
// disk full, disk pulled) removes what it wrote and leaves the earlier
// snapshots as they were.
func Run(ctx context.Context, j Job, o Options) (res *Result, err error) {
	if err := Check(j); err != nil {
		return nil, err
	}
	dest := filepath.Clean(j.Dest)
	if !Here(dest, j.DiskID) {
		return nil, ErrNotHere
	}
	for _, s := range j.Sources {
		info, err := os.Stat(s.Dir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("the folder %s is missing", s.Dir)
		}
	}
	keep := j.Keep
	if keep == 0 {
		keep = DefaultKeep
	}
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	devDir := DeviceDir(dest, j.Device)
	if err := os.MkdirAll(devDir, 0o755); err != nil {
		return nil, err
	}
	done, unfinished, err := scan(devDir)
	if err != nil {
		return nil, err
	}
	for _, u := range unfinished {
		os.RemoveAll(filepath.Join(devDir, u))
	}
	// The last complete snapshot: unchanged files link to its copies.
	prev := map[string]Entry{}
	prevDir := ""
	for i := len(done) - 1; i >= 0 && prevDir == ""; i-- {
		m, err := readManifest(filepath.Join(devDir, done[i]))
		if err != nil {
			continue
		}
		prevDir = filepath.Join(devDir, done[i])
		for _, e := range m.Files {
			if e.M != 0 {
				prev[e.F+"\x00"+e.P] = e
			}
		}
	}
	when := now()
	name := when.Format(nameLayout)
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(devDir, name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if n > 999 {
			return nil, errors.New("too many backups this second")
		}
		name = fmt.Sprintf("%s-%d", when.Format(nameLayout), n)
	}
	snap := filepath.Join(devDir, name)
	if err := os.Mkdir(snap, 0o755); err != nil {
		return nil, err
	}
	finished := false
	defer func() {
		if !finished {
			os.RemoveAll(snap)
		}
	}()

	r := &Result{Snapshot: name}
	man := &Manifest{V: 1, Device: j.Device, When: when.UTC(), Folders: j.Sources, Files: []Entry{}}
	var written []string // copied files, flushed before the manifest
	type check struct {
		target string
		idx    int    // in man.Files
		sum    []byte // nil: a link, size only
	}
	var checks []check
	noLink := false
	var p Progress
	tell := func() {
		if o.Progress != nil {
			o.Progress(p)
		}
	}
	for _, src := range j.Sources {
		p.Folder = src.Label
		tell()
		base := filepath.Clean(src.Dir)
		err := filepath.WalkDir(base, func(fp string, d fs.DirEntry, werr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if werr != nil {
				if fp == base {
					return werr
				}
				r.Skipped = append(r.Skipped, src.Label+"/"+relSlash(base, fp))
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if fp != base && d.IsDir() && j.SkipCache && CacheDir(d.Name()) {
				r.Caches++
				return fs.SkipDir
			}
			if fp != base && mirror.Ignored(d.Name()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil // links, devices and the like are not copied
			}
			info, err := d.Info()
			if err != nil {
				r.Skipped = append(r.Skipped, src.Label+"/"+relSlash(base, fp))
				return nil
			}
			rel := relSlash(base, fp)
			target := filepath.Join(snap, src.Label, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			e := Entry{F: src.Label, P: rel, S: info.Size(), M: info.ModTime().UnixNano()}
			if pe, ok := prev[src.Label+"\x00"+rel]; ok && !noLink && pe.S == e.S && pe.M == e.M {
				lerr := os.Link(filepath.Join(prevDir, src.Label, filepath.FromSlash(rel)), target)
				if lerr == nil {
					r.Linked++
					r.Files++
					r.Bytes += e.S
					checks = append(checks, check{target: target, idx: len(man.Files)})
					man.Files = append(man.Files, e)
					p.Files, p.Bytes = r.Files, r.Bytes
					if r.Files%200 == 0 {
						tell()
					}
					return nil
				}
				if !errors.Is(lerr, fs.ErrNotExist) {
					noLink = true // the disk takes no links (FAT, exFAT): copy from now on
				}
			}
			free, err := freeSpace(snap)
			if err == nil && free-e.S < Reserve {
				return ErrNoRoom
			}
			changed, sum, err := copyFile(fp, target, info)
			if err != nil {
				if errors.Is(err, errSource) {
					r.Skipped = append(r.Skipped, src.Label+"/"+rel)
					return nil
				}
				return err
			}
			if changed {
				e.M = 0 // never linked to: the copy may be torn
			}
			written = append(written, target)
			checks = append(checks, check{target: target, idx: len(man.Files), sum: sum})
			r.Files++
			r.Bytes += e.S
			r.Copied += e.S
			man.Files = append(man.Files, e)
			p.Files, p.Bytes, p.Copied = r.Files, r.Bytes, r.Copied
			tell()
			return nil
		})
		if err != nil {
			if fe := (*fs.PathError)(nil); errors.As(err, &fe) && fe.Path == base {
				return nil, fmt.Errorf("the folder %s cannot be read: %w", base, err)
			}
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := flush(written); err != nil {
		return nil, err
	}
	// CHECK-1: read every copy back before the snapshot counts.
	beforeCheck(snap)
	p.Checking = true
	tell()
	for _, c := range checks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e := &man.Files[c.idx]
		if !copyMatches(c.target, e.S, c.sum) {
			r.Bad = append(r.Bad, e.F+"/"+e.P)
			e.M = 0 // never linked to: the next run copies it again
		} else {
			r.Checked++
		}
		p.Checked = r.Checked + len(r.Bad)
		if p.Checked%200 == 0 {
			tell()
		}
	}
	p.Checking = false
	man.Bad = r.Bad
	man.Bytes = r.Bytes
	man.Skipped = r.Skipped
	b, err := json.Marshal(man)
	if err != nil {
		return nil, err
	}
	mp := filepath.Join(snap, ManifestName)
	if err := writeSynced(mp+".tmp", b); err != nil {
		return nil, err
	}
	if err := os.Rename(mp+".tmp", mp); err != nil {
		return nil, err
	}
	finished = true
	// Keep the newest `keep`, the new one among them.
	all := append(append([]string{}, done...), name)
	sort.Strings(all)
	for len(all) > keep {
		old := all[0]
		all = all[1:]
		if old == name || !snapName.MatchString(old) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(devDir, old)); err == nil {
			r.Removed = append(r.Removed, old)
		}
	}
	p.Files, p.Bytes, p.Copied = r.Files, r.Bytes, r.Copied
	tell()
	return r, nil
}

func relSlash(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.Base(p)
	}
	return filepath.ToSlash(rel)
}

// errSource marks a file that could not be read (skipped, not fatal).
var errSource = errors.New("source")

// copyFile copies src to a new file target with src's time. changed:
// the file was rewritten while it was read; sum: the SHA-256 of what
// was written.
func copyFile(src, target string, info fs.FileInfo) (changed bool, sum []byte, err error) {
	in, err := os.Open(src)
	if err != nil {
		return false, nil, fmt.Errorf("%w: %v", errSource, err)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, nil, err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		out.Close()
		var pe *fs.PathError
		if errors.As(err, &pe) && pe.Path == src {
			os.Remove(target)
			return false, nil, fmt.Errorf("%w: %v", errSource, err)
		}
		return false, nil, err
	}
	if err := closeFile(out); err != nil {
		return false, nil, err
	}
	after, err := os.Stat(src)
	changed = err != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime())
	os.Chtimes(target, info.ModTime(), info.ModTime())
	return changed, h.Sum(nil), nil
}

// copyMatches reads a copy back (CHECK-1): its size, and with sum its
// SHA-256 too. The size counts the bytes read, not what Stat says.
func copyMatches(target string, size int64, sum []byte) bool {
	f, err := os.Open(target)
	if err != nil {
		return false
	}
	defer f.Close()
	if sum == nil {
		info, err := f.Stat()
		return err == nil && info.Mode().IsRegular() && info.Size() == size
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	return err == nil && n == size && bytes.Equal(h.Sum(nil), sum)
}

func writeSynced(p string, b []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Files lists a snapshot's files whose path contains q (case ignored),
// at most max, for picking one to restore.
func Files(dest, diskID, device, snapshot, q string, max int) ([]Entry, int, error) {
	m, err := open(dest, diskID, device, snapshot)
	if err != nil {
		return nil, 0, err
	}
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Entry{}
	n := 0
	for _, e := range m.Files {
		if q != "" && !strings.Contains(strings.ToLower(e.F+"/"+e.P), q) {
			continue
		}
		n++
		if len(out) < max {
			out = append(out, e)
		}
	}
	return out, n, nil
}

func open(dest, diskID, device, snapshot string) (*Manifest, error) {
	if !Here(dest, diskID) {
		return nil, ErrNotHere
	}
	if !snapName.MatchString(snapshot) {
		return nil, ErrNoSnapshot
	}
	m, err := readManifest(filepath.Join(DeviceDir(dest, device), snapshot))
	if err != nil {
		return nil, ErrNoSnapshot
	}
	return m, nil
}

// Restore copies a snapshot's folder (rel "") or one of its files back
// next to the original, under a new name with the snapshot's date:
// "Photos (backup 2026-12-19 1530)" beside the folder, "a (backup
// 2026-12-19 1530).txt" beside the file. Nothing is ever overwritten.
// It returns where the copy went.
func Restore(dest, diskID, device, snapshot, label, rel string) (string, error) {
	m, err := open(dest, diskID, device, snapshot)
	if err != nil {
		return "", err
	}
	var src *Source
	for i := range m.Folders {
		if m.Folders[i].Label == label {
			src = &m.Folders[i]
		}
	}
	if src == nil {
		return "", errors.New("no such folder in this backup")
	}
	snapDir := filepath.Join(DeviceDir(dest, device), snapshot)
	stamp := "backup " + m.When.Local().Format("2006-01-02 1504")
	if rel != "" {
		var hit *Entry
		for i := range m.Files {
			if m.Files[i].F == label && m.Files[i].P == rel {
				hit = &m.Files[i]
				break
			}
		}
		if hit == nil || !filepath.IsLocal(filepath.FromSlash(rel)) {
			return "", errors.New("no such file in this backup")
		}
		dir := filepath.Join(src.Dir, filepath.FromSlash(path.Dir(rel)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		base := path.Base(rel)
		ext := path.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		if stem == "" { // ".bashrc"
			stem, ext = base, ""
		}
		for n := 1; n < 1000; n++ {
			name := fmt.Sprintf("%s (%s)%s", stem, stamp, ext)
			if n > 1 {
				name = fmt.Sprintf("%s (%s %d)%s", stem, stamp, n, ext)
			}
			to := filepath.Join(dir, name)
			err := restoreFile(filepath.Join(snapDir, label, filepath.FromSlash(rel)), to, *hit)
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return to, err
		}
		return "", errors.New("too many restored copies here")
	}
	parent := filepath.Dir(filepath.Clean(src.Dir))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	var to string
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s (%s)", filepath.Base(filepath.Clean(src.Dir)), stamp)
		if n > 1 {
			name = fmt.Sprintf("%s (%s %d)", filepath.Base(filepath.Clean(src.Dir)), stamp, n)
		}
		to = filepath.Join(parent, name)
		err := os.Mkdir(to, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || n > 999 {
			return "", err
		}
	}
	for _, e := range m.Files {
		if e.F != label || !filepath.IsLocal(filepath.FromSlash(e.P)) {
			continue
		}
		t := filepath.Join(to, filepath.FromSlash(e.P))
		if err := os.MkdirAll(filepath.Dir(t), 0o755); err != nil {
			return to, err
		}
		if err := restoreFile(filepath.Join(snapDir, label, filepath.FromSlash(e.P)), t, e); err != nil {
			return to, err
		}
	}
	return to, nil
}

// restoreFile copies one file out of a snapshot to a name that must
// not exist yet; the snapshot's copy must be a regular file.
func restoreFile(from, to string, e Entry) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file", from)
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(to)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if e.M != 0 {
		t := time.Unix(0, e.M)
		os.Chtimes(to, t, t)
	}
	return nil
}
