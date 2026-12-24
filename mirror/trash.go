package mirror

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Trash receives local files the mirror removes because they were
// deleted in orOS (or replaced by a newer version of a file deleted
// here). Nothing the engine removes is gone for good.
type Trash interface {
	Move(abs, folder, rel string) error
}

// DirTrash keeps removed files in Root/<YYYY-MM-DD>/<folder>/<rel>
// and forgets days older than Keep. It also never holds more than
// MaxBytes (TRASH-2, Chris 2026-12-23: 20 GB or a tenth of the disk,
// whichever is smaller): past it the oldest days go first, and when
// one day alone is too much, its oldest files (modification time). One mass
// removal (the 120 GB of 2026-12-12..19) can no longer fill the disk.
type DirTrash struct {
	Root     string
	Keep     time.Duration
	MaxBytes int64 // 0 = TrashLimit(Root)
	Now      func() time.Time

	mu    sync.Mutex
	since int64 // bytes moved in since the last size check
}

// TrashMax and TrashShare make the default limit: the smaller of
// 20 GB and a tenth of the trash's disk.
const (
	TrashMax   = 20 << 30
	TrashShare = 10
	// trashCheckEvery: Move checks the size after this much came in.
	trashCheckEvery = 1 << 30
)

// TrashLimit is the default size limit for a trash at root.
func TrashLimit(root string) int64 {
	dir := root
	for dir != "" {
		if n, err := diskSize(dir); err == nil && n > 0 {
			if n/TrashShare < TrashMax {
				return n / TrashShare
			}
			return TrashMax
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return TrashMax
}

func (t *DirTrash) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

func (t *DirTrash) limit() int64 {
	if t.MaxBytes > 0 {
		return t.MaxBytes
	}
	return TrashLimit(t.Root)
}

func (t *DirTrash) Move(abs, folder, rel string) error {
	dst := filepath.Join(t.Root, t.now().Format("2006-01-02"), safeName(folder), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	dst = freePath(dst)
	var n int64
	if fi, err := os.Lstat(abs); err == nil {
		n = fi.Size()
	}
	if err := os.Rename(abs, dst); err != nil {
		// Another disk: copy, then remove.
		if err := copyFile(abs, dst); err != nil {
			os.Remove(dst)
			return err
		}
		if err := os.Remove(abs); err != nil {
			return err
		}
	}
	t.mu.Lock()
	t.since += n
	check := t.since >= trashCheckEvery || n >= t.limit()
	if check {
		t.since = 0
	}
	t.mu.Unlock()
	if check {
		t.Purge()
	}
	return nil
}

// trashFile is one file kept in the trash.
type trashFile struct {
	path string
	day  string
	size int64
}

// days lists the day folders, oldest first.
func (t *DirTrash) days() ([]string, error) {
	ents, err := os.ReadDir(t.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if _, err := time.ParseInLocation("2006-01-02", e.Name(), time.Local); err == nil && e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// files lists the files of the day folders, oldest day first and, in
// a day, the oldest content (modification time) first.
func (t *DirTrash) files() ([]trashFile, error) {
	days, err := t.days()
	if err != nil {
		return nil, err
	}
	var out []trashFile
	for _, d := range days {
		var in []trashFile
		var at []time.Time
		filepath.WalkDir(filepath.Join(t.Root, d), func(p string, de os.DirEntry, err error) error {
			if err != nil || de.IsDir() {
				return nil
			}
			if fi, err := de.Info(); err == nil {
				in = append(in, trashFile{path: p, day: d, size: fi.Size()})
				at = append(at, fi.ModTime())
			}
			return nil
		})
		idx := make([]int, len(in))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return at[idx[a]].Before(at[idx[b]]) })
		for _, i := range idx {
			out = append(out, in[i])
		}
	}
	return out, nil
}

// Size is what the trash holds.
func (t *DirTrash) Size() (bytes, files int64, err error) {
	fs, err := t.files()
	for _, f := range fs {
		bytes += f.size
		files++
	}
	return bytes, files, err
}

// Limit is the size the trash keeps to.
func (t *DirTrash) Limit() int64 { return t.limit() }

// Purge removes trash days older than Keep (30 days by default), then
// the oldest files while the trash is over its size limit.
func (t *DirTrash) Purge() error {
	keep := t.Keep
	if keep <= 0 {
		keep = 30 * 24 * time.Hour
	}
	days, err := t.days()
	if err != nil {
		return err
	}
	limit := t.now().Add(-keep)
	for _, d := range days {
		day, _ := time.ParseInLocation("2006-01-02", d, time.Local)
		if day.Add(24 * time.Hour).Before(limit) {
			os.RemoveAll(filepath.Join(t.Root, d))
		}
	}
	fs, err := t.files()
	if err != nil {
		return err
	}
	var total int64
	for _, f := range fs {
		total += f.size
	}
	max := t.limit()
	touched := map[string]bool{}
	for _, f := range fs {
		if total <= max {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
			touched[f.day] = true
		}
	}
	for d := range touched {
		removeEmptyDirs(filepath.Join(t.Root, d))
	}
	return nil
}

// Empty removes every day folder of the trash (the settings page's
// "Empty the trash", on the person's yes); nothing else in Root.
func (t *DirTrash) Empty() error {
	days, err := t.days()
	if err != nil {
		return err
	}
	var first error
	for _, d := range days {
		if err := os.RemoveAll(filepath.Join(t.Root, d)); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// removeEmptyDirs removes the empty folders under dir, and dir when it
// is left empty.
func removeEmptyDirs(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() {
			removeEmptyDirs(filepath.Join(dir, e.Name()))
		}
	}
	os.Remove(dir) // only when empty
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 0x20 {
			return '_'
		}
		return r
	}, s)
	if s == "" || s == "." || s == ".." {
		return "_"
	}
	return s
}

func freePath(p string) string {
	if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for n := 2; ; n++ {
		c := base + " (" + itoa(n) + ")" + ext
		if _, err := os.Lstat(c); errors.Is(err, os.ErrNotExist) {
			return c
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
