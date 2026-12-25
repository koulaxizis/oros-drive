package mirror

// DIR-M (Chris 2026-12-25, laptop test of USB beta.20): folders of a
// mirrored folder travel like files, empty ones too, through the vault
// manifest's folder list (orOS VD-DIR, vault.Remote.Dirs). The rules are
// the ones files follow:
//
//   - A folder made here is listed in orOS; a folder listed in orOS is
//     made here.
//   - Only a folder both sides had at the last pass (State.Dirs) is ever
//     deleted, so a fresh or lost state never deletes a folder.
//   - A folder deleted here leaves a tombstone in orOS only when every
//     orOS file under it goes in the same pass (not while deletions are
//     held); orOS removes it only when it is empty.
//   - A tombstone removes a folder here only when it is empty; one that
//     still holds something is listed again (what is here wins).
//   - A manifest without a folder list (an older writer) deletes no
//     folder here.
//   - The mirrored folder itself is never removed, and is listed with its
//     parents while it holds no file in orOS (an empty ~/Music shows).

import (
	"path"
	"sort"
	"strings"
	"time"

	"github.com/koulaxizis/oros-drive/vault"
)

// dirOp is one change to the manifest's folder list.
type dirOp struct {
	pair *Pair
	st   *State // nil for the mirrored folder and its parents
	rel  string
	full string
	live bool
}

// apply writes the op into the manifest; false when it was there already.
func (o dirOp) apply(remote *vault.Remote, now time.Time) bool {
	if o.live {
		return remote.SetDir(o.full, true, now)
	}
	if remote.SetDir(o.full, false, now) {
		return true
	}
	if _, ok := remote.Dirs[o.full]; ok {
		return false // a tombstone already
	}
	// A folder that was there because of its files (vault.js does the
	// same, hadFilesUnder).
	if remote.Dirs == nil {
		remote.Dirs = map[string]vault.DirEntry{}
	}
	remote.Dirs[o.full] = vault.DirEntry{M: vault.ISO(now), X: 1}
	return true
}

// libraryDir: a folder that holds libraries whole (LIB-1).
func libraryDir(rel string) bool { return LibraryRel(rel + "/x") }

// ancestors calls fn for each folder above rel, nearest first, and stops
// when fn returns false.
func ancestors(rel string, fn func(dir string) bool) {
	for d := path.Dir(rel); d != "." && d != "/" && d != ""; d = path.Dir(d) {
		if !fn(d) {
			return
		}
	}
}

// planDirs runs after the file steps of planFolder: downloads are in,
// local deletions done, remote deletions in todo.
func (e *Engine) planDirs(p *Pair, f Folder, st *State, remote *vault.Remote, sc *scanResult, cloud map[string]vault.Entry, todo []*work, held bool, fs *FolderStatus) {
	prefix := p.Remote + "/"
	keep := func(rel string) bool {
		return !ignoredRel(rel) && (p.Libraries || !libraryDir(rel)) && RelOK(rel, goos)
	}
	if !p.Libraries {
		for rel := range st.Dirs {
			if libraryDir(rel) {
				delete(st.Dirs, rel) // forgotten, never an action
			}
		}
	}

	listed := map[string]vault.DirEntry{}
	for full, d := range remote.Dirs {
		if rel, ok := strings.CutPrefix(full, prefix); ok && keep(rel) {
			listed[rel] = d
		}
	}
	gone := map[string]bool{}
	for _, w := range todo {
		if w.delete && w.pair == p {
			gone[w.rel] = true
		}
	}
	// filled: holds an orOS file; stays: holds one this pass keeps.
	filled, stays := map[string]bool{}, map[string]bool{}
	for rel := range cloud {
		ancestors(rel, func(d string) bool {
			if filled[d] {
				return false
			}
			filled[d] = true
			return true
		})
		if !gone[rel] {
			ancestors(rel, func(d string) bool {
				if stays[d] {
					return false
				}
				stays[d] = true
				return true
			})
		}
	}
	here := func(rel string) bool {
		if sc.dirs[rel] {
			return true
		}
		if caseFolds(goos) {
			_, ok := sc.dirFold[strings.ToLower(rel)]
			return ok
		}
		return false
	}

	all := map[string]bool{}
	for rel := range sc.dirs {
		if keep(rel) {
			all[rel] = true
		}
	}
	for _, m := range []map[string]bool{filled, st.Dirs} {
		for rel := range m {
			all[rel] = true
		}
	}
	for rel := range listed {
		all[rel] = true
	}
	rels := make([]string, 0, len(all))
	for rel := range all {
		rels = append(rels, rel)
	}
	// Deepest first, so a folder emptied of its folders can go too.
	sort.Sort(sort.Reverse(sort.StringSlice(rels)))
	df, canDir := f.(DirFolder)
	for _, rel := range rels {
		if under(sc.unread, rel) || skippedHere(fs.Skipped, rel) {
			continue // an unreadable folder is not a deleted one
		}
		d, isListed := listed[rel]
		live := isListed && d.Live()
		there := live || filled[rel]
		known := st.Dirs[rel]
		switch {
		case here(rel) && there:
			st.Dirs[rel] = true
		case here(rel):
			if isListed && !d.Live() && known && remote.Dirs != nil {
				// Deleted in orOS.
				if held || !canDir {
					continue
				}
				if _, err := f.Stat(rel); isNotExist(err) {
					delete(st.Dirs, rel)
					continue
				}
				if err := df.RemoveDir(rel); err == nil {
					delete(st.Dirs, rel)
					e.log("dir-delete-local", p.Name(), rel, "")
					continue
				}
				// Not empty: what is here wins, the folder is listed again.
			} else if isListed && !d.Live() && held {
				continue
			}
			e.dirOps = append(e.dirOps, dirOp{pair: p, st: st, rel: rel, full: prefix + rel, live: true})
		case there:
			if known {
				// Deleted here.
				if !held && !stays[rel] {
					e.dirOps = append(e.dirOps, dirOp{pair: p, st: st, rel: rel, full: prefix + rel, live: false})
				}
				continue
			}
			if live && canDir {
				if err := df.Mkdir(rel); err != nil {
					e.log("error", p.Name(), rel, err.Error())
					continue
				}
				st.Dirs[rel] = true
				e.log("dir-local", p.Name(), rel, "")
			}
		default:
			delete(st.Dirs, rel)
		}
	}

	// The mirrored folder and its parents, while no file shows it.
	hasFile := false
	for full := range remote.Files {
		if strings.HasPrefix(full, prefix) {
			hasFile = true
			break
		}
	}
	if !hasFile && !remote.LiveDir(p.Remote) {
		for q := p.Remote; q != vault.RootPath && q != "/" && q != "."; q = path.Dir(q) {
			e.dirOps = append(e.dirOps, dirOp{pair: p, full: q, live: true})
		}
	}
}

// committedDirs updates the states once the manifest holding ops is in.
func (e *Engine) committedDirs(ops []dirOp) {
	for _, o := range ops {
		if o.st == nil {
			continue
		}
		if o.live {
			o.st.Dirs[o.rel] = true
			e.log("dir-remote", o.pair.Name(), o.rel, "")
		} else {
			delete(o.st.Dirs, o.rel)
			e.log("dir-delete-remote", o.pair.Name(), o.rel, "")
		}
	}
}
