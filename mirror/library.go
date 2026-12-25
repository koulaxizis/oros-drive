package mirror

// LIB-1 (Chris 2026-12-25: «να συγχρονίζουν μόνο τα αρχεία του χρήστη»):
// downloaded libraries and offline content (Kiwix ZIM encyclopedias,
// offline map tiles, AI models) are not the person's own files, and one of
// them can be gigabytes. By default a mirrored folder leaves them on this
// computer; the person can pick them per folder (Pair.Libraries). Leaving
// them out deletes nothing on either side: a library file in the cloud is
// not downloaded and not deleted, one here is not uploaded and not moved,
// and what the state knew of them is forgotten without an action.

import (
	"regexp"
	"strings"
)

// libraryExts are the file types that are libraries, not documents.
var libraryExts = []string{
	".zim",                             // Kiwix encyclopedias
	".pmtiles", ".mbtiles", ".osm.pbf", // offline maps
	".gguf", ".safetensors", ".ckpt", // AI models
}

// zimPartRe: a ZIM split into parts (wikipedia.zimaa, .zimab…).
var zimPartRe = regexp.MustCompile(`\.zim[a-z]{2}$`)

// libraryDirs are folders that hold libraries whole.
var libraryDirs = map[string]bool{"kiwix": true, "oros-library": true}

// LibraryRel reports whether a path inside a mirrored folder is library
// content: a library file type, or anything under a library folder.
func LibraryRel(rel string) bool {
	l := strings.ToLower(rel)
	segs := strings.Split(l, "/")
	for _, s := range segs[:len(segs)-1] {
		if libraryDirs[s] {
			return true
		}
	}
	name := segs[len(segs)-1]
	for _, e := range libraryExts {
		if strings.HasSuffix(name, e) {
			return true
		}
	}
	return zimPartRe.MatchString(name)
}
