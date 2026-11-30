//go:build windows

package app

import (
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/koulaxizis/oros-drive/mirror"
)

// treeWatch is one mirrored folder watched as a whole tree. It lives on
// the heap for as long as a read is pending: the system writes into ov
// and buf after ReadDirectoryChanges returns.
type treeWatch struct {
	ov   windows.Overlapped
	buf  [64 << 10]byte // DWORD aligned: ov is 32 (amd64) or 20 (386) bytes
	root string
	h    windows.Handle
}

const watchMask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE

// startWatch opens one handle per root and watches its whole tree
// (WATCH-1). Nothing inside a mirrored folder is held open, so Explorer
// can delete any folder in it, subfolders and all.
func startWatch(roots []string, raw chan<- string, end <-chan struct{}) (func(), error) {
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	for _, r := range roots {
		t, err := openTree(r)
		if err != nil {
			continue // not watchable (gone, network disk): the periodic pass covers it
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			t.run(stop, raw, end)
		}()
	}
	return func() {
		windows.SetEvent(stop)
		wg.Wait()
		windows.CloseHandle(stop)
	}, nil
}

func openTree(root string) (*treeWatch, error) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	return &treeWatch{root: root, h: h}, nil
}

func (t *treeWatch) run(stop windows.Handle, raw chan<- string, end <-chan struct{}) {
	defer windows.CloseHandle(t.h)
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(ev)
	for {
		t.ov = windows.Overlapped{HEvent: ev}
		windows.ResetEvent(ev)
		if windows.ReadDirectoryChanges(t.h, &t.buf[0], uint32(len(t.buf)), true, watchMask, nil, &t.ov, 0) != nil {
			return
		}
		r, err := windows.WaitForMultipleObjects([]windows.Handle{ev, stop}, false, windows.INFINITE)
		var n uint32
		if err != nil || r != windows.WAIT_OBJECT_0 {
			// Closing: cancel the read and wait for it to end before
			// the handle (and t) go away.
			windows.CancelIoEx(t.h, &t.ov)
			windows.GetOverlappedResult(t.h, &t.ov, &n, true)
			return
		}
		err = windows.GetOverlappedResult(t.h, &t.ov, &n, false)
		switch {
		case err == windows.ERROR_NOTIFY_ENUM_DIR || (err == nil && n == 0):
			// Too many changes for the buffer: something changed.
			if !send(raw, end, t.root) {
				return
			}
			continue
		case err != nil:
			return // the folder went away or cannot be read: the periodic pass covers it
		}
		for _, name := range notifyNames(t.buf[:n]) {
			if ignoredPath(name) {
				continue
			}
			if !send(raw, end, filepath.Join(t.root, name)) {
				return
			}
		}
	}
}

// notifyNames reads the relative names out of FILE_NOTIFY_INFORMATION
// records.
func notifyNames(b []byte) []string {
	var out []string
	for off := 0; off+12 <= len(b); {
		fi := (*windows.FileNotifyInformation)(unsafe.Pointer(&b[off]))
		l := int(fi.FileNameLength / 2)
		if off+12+l*2 > len(b) {
			break
		}
		out = append(out, windows.UTF16ToString(unsafe.Slice(&fi.FileName, l)))
		if fi.NextEntryOffset == 0 {
			break
		}
		off += int(fi.NextEntryOffset)
	}
	return out
}

// ignoredPath: a change under an ignored name (a scratch file or a
// folder the mirror skips) does not start a pass, as the per-folder
// watcher never watched inside such folders.
func ignoredPath(rel string) bool {
	for _, part := range strings.Split(rel, `\`) {
		if mirror.Ignored(part) {
			return true
		}
	}
	return false
}
