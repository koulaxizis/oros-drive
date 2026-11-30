package app

import (
	"strings"
	"testing"

	"github.com/koulaxizis/oros-drive/internal/config"
	"github.com/koulaxizis/oros-drive/mirror"
)

// KEEP-OWN: every orOS folder a mirrored folder writes to stays out of
// the Explorer folder's downloads, whatever the device and user names.
func TestOwnFoldersCoverEveryMirroredFolder(t *testing.T) {
	s := config.Settings{Device: "Νέο PC", Folders: []mirror.Pair{
		{Remote: "/internal/Drive/ckDesktop/Documents"}, // mirrored before a rename
		{Remote: "/internal/Drive/Νέο PC/Desktop"},      // inside Drive/<device>
		{Remote: "/internal/Pictures/Holidays"},         // outside Drive
		{Remote: "/internal"},                           // never the whole disk
		{Remote: "/other/x"},
	}}
	got := strings.Join(ownFolders(s), " | ")
	want := "Drive/ckDesktop/Documents | Drive/Νέο PC | Pictures/Holidays"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := ownFolders(config.Settings{}); len(got) != 0 {
		t.Fatal(got)
	}
}
