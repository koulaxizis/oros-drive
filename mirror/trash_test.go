package mirror

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TRASH-2: the trash keeps to its size limit, oldest days first, then
// the oldest files of a day; days past Keep go; Empty takes only the
// day folders.
func TestTrashKeepsToItsSizeLimit(t *testing.T) {
	root := t.TempDir()
	src := t.TempDir()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
	tr := &DirTrash{Root: root, MaxBytes: 1000, Now: func() time.Time { return now }}
	put := func(day time.Time, rel string, n int, age time.Duration) {
		t.Helper()
		now = day
		p := filepath.Join(src, filepath.Base(rel))
		if err := os.WriteFile(p, []byte(strings.Repeat("x", n)), 0o600); err != nil {
			t.Fatal(err)
		}
		mt := day.Add(-age)
		os.Chtimes(p, mt, mt)
		if err := tr.Move(p, "Documents", rel); err != nil {
			t.Fatal(err)
		}
	}
	d1, d2, d3 := now.AddDate(0, 0, -2), now.AddDate(0, 0, -1), now
	put(d1, "old/a.txt", 300, 0)
	put(d2, "b.txt", 300, 0)
	put(d3, "c1.txt", 300, 2*time.Hour)
	put(d3, "c2.txt", 300, time.Hour)
	if err := tr.Purge(); err != nil {
		t.Fatal(err)
	}
	if b, n, _ := tr.Size(); b != 900 || n != 3 {
		t.Fatalf("%d bytes in %d files", b, n)
	}
	if _, err := os.Stat(filepath.Join(root, d1.Format("2006-01-02"))); !os.IsNotExist(err) {
		t.Fatal("the oldest day did not go first:", err)
	}
	// One day alone over the limit: its oldest files go.
	put(d3, "big.bin", 800, 0)
	tr.Purge()
	if b, _, _ := tr.Size(); b > 1000 {
		t.Fatal("over the limit:", b)
	}
	if _, err := os.Stat(filepath.Join(root, d3.Format("2006-01-02"), "Documents", "big.bin")); err != nil {
		t.Fatal("the newest file went:", err)
	}
	if _, err := os.Stat(filepath.Join(root, d3.Format("2006-01-02"), "Documents", "c1.txt")); !os.IsNotExist(err) {
		t.Fatal("the oldest file of the day stayed:", err)
	}
	// Past Keep: the day goes whatever its size.
	tr.MaxBytes = 1 << 40
	put(d3, "small.txt", 1, 0)
	now = d3.AddDate(0, 0, 40)
	tr.Purge()
	if b, n, _ := tr.Size(); b != 0 || n != 0 {
		t.Fatalf("40 days later: %d bytes in %d files", b, n)
	}
	// Empty: day folders only.
	put(d3, "e.txt", 5, 0)
	other := filepath.Join(root, "not-a-day")
	os.MkdirAll(other, 0o700)
	if err := tr.Empty(); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := tr.Size(); b != 0 {
		t.Fatal("not empty", b)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("Empty took a folder that is not a day:", err)
	}
}

// A mass removal stops at the limit while it runs: Move checks the size
// every trashCheckEvery bytes, and at once for a file as big as the limit.
func TestTrashChecksItsSizeWhileFilling(t *testing.T) {
	root, src := t.TempDir(), t.TempDir()
	tr := &DirTrash{Root: root, MaxBytes: 100}
	p := filepath.Join(src, "f")
	os.WriteFile(p, []byte(strings.Repeat("y", 150)), 0o600)
	if err := tr.Move(p, "Music", "f"); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := tr.Size(); b != 0 {
		t.Fatal("a file over the limit stayed:", b)
	}
	if TrashLimit(root) <= 0 || TrashLimit(root) > TrashMax {
		t.Fatal(TrashLimit(root))
	}
}
