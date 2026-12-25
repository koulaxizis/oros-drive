package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, p, s string, at time.Time) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, at, at)
}

type fixture struct {
	src, dest string
	job       Job
	clock     time.Time
}

func newFixture(t *testing.T) *fixture {
	dir := t.TempDir()
	f := &fixture{src: filepath.Join(dir, "home", "Docs"), dest: filepath.Join(dir, "disk"), clock: time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)}
	os.MkdirAll(f.dest, 0o755)
	old := time.Now().Add(-time.Hour)
	write(t, filepath.Join(f.src, "a.txt"), "alpha", old)
	write(t, filepath.Join(f.src, "sub", "b.txt"), "bravo", old)
	write(t, filepath.Join(f.src, "~$lock.docx"), "lock", old)
	id, err := Prepare(f.dest)
	if err != nil {
		t.Fatal(err)
	}
	f.job = Job{Dest: f.dest, DiskID: id, Device: "PC", Sources: Labels([]string{f.src}), Keep: 3}
	return f
}

func (f *fixture) run(t *testing.T) *Result {
	t.Helper()
	f.clock = f.clock.Add(time.Hour)
	r, err := Run(context.Background(), f.job, Options{Now: func() time.Time { return f.clock }})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSnapshotsCopyOnlyChangesAndKeepTheNewest(t *testing.T) {
	f := newFixture(t)
	r1 := f.run(t)
	if r1.Files != 2 || r1.Linked != 0 || r1.Copied != 10 {
		t.Fatalf("first run: %+v", r1)
	}
	snap1 := filepath.Join(DeviceDir(f.dest, "PC"), r1.Snapshot)
	if b, _ := os.ReadFile(filepath.Join(snap1, "Docs", "sub", "b.txt")); string(b) != "bravo" {
		t.Fatalf("copy: %q", b)
	}
	if _, err := os.Stat(filepath.Join(snap1, "Docs", "~$lock.docx")); err == nil {
		t.Fatal("an editor lock file was copied")
	}
	// One change: the other file links to the first snapshot's copy.
	write(t, filepath.Join(f.src, "a.txt"), "alpha 2", time.Now())
	r2 := f.run(t)
	if r2.Files != 2 || r2.Copied != 7 {
		t.Fatalf("second run: %+v", r2)
	}
	if runtime.GOOS != "windows" && r2.Linked != 1 {
		t.Fatalf("unchanged file not linked: %+v", r2)
	}
	snap2 := filepath.Join(DeviceDir(f.dest, "PC"), r2.Snapshot)
	if b, _ := os.ReadFile(filepath.Join(snap2, "Docs", "a.txt")); string(b) != "alpha 2" {
		t.Fatalf("changed copy: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(snap1, "Docs", "a.txt")); string(b) != "alpha" {
		t.Fatalf("old snapshot changed: %q", b)
	}
	// Keep 3: the fourth run removes the first snapshot, never the source.
	f.run(t)
	r4 := f.run(t)
	if len(r4.Removed) != 1 || r4.Removed[0] != r1.Snapshot {
		t.Fatalf("removed %v", r4.Removed)
	}
	list, err := List(f.dest, f.job.DiskID, "PC")
	if err != nil || len(list) != 3 || list[0].Name != r4.Snapshot {
		t.Fatalf("list %v %v", list, err)
	}
	if _, err := os.Stat(filepath.Join(f.src, "sub", "b.txt")); err != nil {
		t.Fatal("the source lost a file")
	}
}

func TestUnfinishedSnapshotIsNeverListedAndGoesNextRun(t *testing.T) {
	f := newFixture(t)
	dev := DeviceDir(f.dest, "PC")
	half := filepath.Join(dev, "2026-12-18_090000")
	write(t, filepath.Join(half, "Docs", "a.txt"), "half", time.Now())
	other := filepath.Join(dev, "my notes")
	os.MkdirAll(other, 0o755)
	list, _ := List(f.dest, f.job.DiskID, "PC")
	if len(list) != 0 {
		t.Fatalf("an unfinished snapshot was listed: %v", list)
	}
	f.run(t)
	if _, err := os.Stat(half); err == nil {
		t.Fatal("the unfinished snapshot stayed")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("a folder that is not a snapshot was removed")
	}
	if _, err := Restore(f.dest, f.job.DiskID, "PC", "2026-12-18_090000", "Docs", "a.txt"); !errors.Is(err, ErrNoSnapshot) {
		t.Fatalf("restored from an unfinished snapshot: %v", err)
	}
}

func TestStoppedRunLeavesNothing(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, f.job, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	ents, _ := os.ReadDir(DeviceDir(f.dest, "PC"))
	if len(ents) != 0 {
		t.Fatalf("a stopped run left %v", ents)
	}
}

func TestFullDiskStopsAndKeepsOlderSnapshots(t *testing.T) {
	f := newFixture(t)
	r1 := f.run(t)
	write(t, filepath.Join(f.src, "a.txt"), "new", time.Now())
	freeSpace = func(string) (int64, error) { return Reserve, nil }
	defer func() { freeSpace = diskFree }()
	f.clock = f.clock.Add(time.Hour)
	if _, err := Run(context.Background(), f.job, Options{Now: func() time.Time { return f.clock }}); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("got %v", err)
	}
	list, _ := List(f.dest, f.job.DiskID, "PC")
	if len(list) != 1 || list[0].Name != r1.Snapshot {
		t.Fatalf("list %v", list)
	}
}

func TestNoDiskNoWrite(t *testing.T) {
	f := newFixture(t)
	// The disk is unplugged: its mount point is an empty folder.
	os.RemoveAll(f.dest)
	os.MkdirAll(f.dest, 0o755)
	if _, err := Run(context.Background(), f.job, Options{}); !errors.Is(err, ErrNotHere) {
		t.Fatalf("got %v", err)
	}
	if ents, _ := os.ReadDir(f.dest); len(ents) != 0 {
		t.Fatalf("wrote to a disk that is not the backup disk: %v", ents)
	}
	// Another disk, marked for another backup.
	if _, err := Prepare(f.dest); err != nil {
		t.Fatal(err)
	}
	if Here(f.dest, f.job.DiskID) {
		t.Fatal("another disk counted as this one")
	}
}

func TestBackupFolderMayNotOverlapASource(t *testing.T) {
	f := newFixture(t)
	j := f.job
	j.Dest = filepath.Join(f.src, "inside")
	if err := Check(j); err == nil {
		t.Fatal("a backup inside the folder it copies was accepted")
	}
	j.Dest = f.dest
	j.Sources = Labels([]string{filepath.Join(f.dest, Root, "PC")})
	if err := Check(j); err == nil {
		t.Fatal("copying the backup folder into itself was accepted")
	}
	if l := Labels([]string{"/a/Docs", "/b/Docs", "/c/backup.json"}); l[0].Label != "Docs" || l[1].Label != "Docs 2" || l[2].Label == "backup.json" {
		t.Fatalf("labels %v", l)
	}
}

func TestRestoreGoesNextToTheOriginalNeverOverIt(t *testing.T) {
	f := newFixture(t)
	r := f.run(t)
	write(t, filepath.Join(f.src, "sub", "b.txt"), "changed since", time.Now())
	to, err := Restore(f.dest, f.job.DiskID, "PC", r.Snapshot, "Docs", "sub/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(to) != filepath.Join(f.src, "sub") || !strings.HasPrefix(filepath.Base(to), "b (backup ") || filepath.Ext(to) != ".txt" {
		t.Fatalf("restored to %s", to)
	}
	if b, _ := os.ReadFile(to); string(b) != "bravo" {
		t.Fatalf("restored %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(f.src, "sub", "b.txt")); string(b) != "changed since" {
		t.Fatal("the original was overwritten")
	}
	to2, err := Restore(f.dest, f.job.DiskID, "PC", r.Snapshot, "Docs", "sub/b.txt")
	if err != nil || to2 == to {
		t.Fatalf("second restore %s %v", to2, err)
	}
	if _, err := Restore(f.dest, f.job.DiskID, "PC", r.Snapshot, "Docs", "../../etc/passwd"); err == nil {
		t.Fatal("a path outside the backup was restored")
	}
	// The whole folder goes beside the original folder.
	dir, err := Restore(f.dest, f.job.DiskID, "PC", r.Snapshot, "Docs", "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != filepath.Dir(f.src) || !strings.HasPrefix(filepath.Base(dir), "Docs (backup ") {
		t.Fatalf("folder restored to %s", dir)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "alpha" {
		t.Fatalf("folder restore %q", b)
	}
	got, n, err := Files(f.dest, f.job.DiskID, "PC", r.Snapshot, "SUB", 10)
	if err != nil || n != 1 || got[0].P != "sub/b.txt" {
		t.Fatalf("files %v %d %v", got, n, err)
	}
}

func TestLinksAndOddEntriesAreNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need rights on Windows")
	}
	f := newFixture(t)
	outside := filepath.Join(filepath.Dir(f.src), "secret")
	write(t, filepath.Join(outside, "s.txt"), "s", time.Now())
	os.Symlink(outside, filepath.Join(f.src, "link"))
	os.Symlink(filepath.Join(outside, "s.txt"), filepath.Join(f.src, "s.txt"))
	r := f.run(t)
	if r.Files != 2 {
		t.Fatalf("followed a link: %+v", r)
	}
}

// CHECK-1: every copy is read back before backup.json; a spoiled copy
// is listed and copied again next time, never linked to.
func TestCopiesAreCheckedAndABadOneIsCopiedAgain(t *testing.T) {
	f := newFixture(t)
	r1 := f.run(t)
	if r1.Checked != 2 || len(r1.Bad) != 0 {
		t.Fatalf("first run checks: %+v", r1)
	}
	beforeCheck = func(snap string) {
		os.WriteFile(filepath.Join(snap, "Docs", "a.txt"), []byte("alpha, torn"), 0o644)
	}
	r2 := f.run(t)
	beforeCheck = func(string) {}
	// a.txt was linked to the first copy, so the spoil reaches both;
	// where links are refused it was copied anew. Either way it is bad.
	if len(r2.Bad) != 1 || r2.Bad[0] != "Docs/a.txt" || r2.Checked != 1 {
		t.Fatalf("second run checks: %+v", r2)
	}
	m, err := readManifest(filepath.Join(DeviceDir(f.dest, "PC"), r2.Snapshot))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Files {
		if e.P == "a.txt" && e.M != 0 {
			t.Fatal("a bad copy must not be linked to later")
		}
	}
	if len(m.Bad) != 1 {
		t.Fatalf("manifest bad: %v", m.Bad)
	}
	r3 := f.run(t)
	if len(r3.Bad) != 0 || r3.Checked != 2 || r3.Copied < 5 {
		t.Fatalf("third run copies it again: %+v", r3)
	}
	b, _ := os.ReadFile(filepath.Join(DeviceDir(f.dest, "PC"), r3.Snapshot, "Docs", "a.txt"))
	if string(b) != "alpha" {
		t.Fatalf("fresh copy: %q", b)
	}
}

// SKIP-CACHE: off by default; on, cache-named folders stay out.
func TestCacheFoldersStayOutOnlyWhenAsked(t *testing.T) {
	f := newFixture(t)
	old := time.Now().Add(-time.Hour)
	write(t, filepath.Join(f.src, "web", "node_modules", "x", "i.js"), "js", old)
	write(t, filepath.Join(f.src, ".cache", "c.bin"), "c", old)
	write(t, filepath.Join(f.src, "Cache", "d.bin"), "d", old)
	write(t, filepath.Join(f.src, "py", "__pycache__", "m.pyc"), "p", old)
	write(t, filepath.Join(f.src, "cachet", "keep.txt"), "k", old)
	r := f.run(t)
	if r.Files != 7 || r.Caches != 0 {
		t.Fatalf("default copies everything: %+v", r)
	}
	f.job.SkipCache = true
	r = f.run(t)
	if r.Files != 3 || r.Caches != 4 {
		t.Fatalf("skip caches: %+v", r)
	}
	if !CacheDir("NODE_MODULES") || CacheDir("cachet") || CacheDir("tmp") {
		t.Fatal("CacheDir")
	}
}
