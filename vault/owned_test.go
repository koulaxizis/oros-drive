package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Δ3: a file sealed where it was read is the same envelope as Seal
// makes (it opens with the same key, and orOS reads it: interop), the
// entry is the same, and the content needs one buffer, not two.
func TestUploadOwnedSealsInPlace(t *testing.T) {
	st := NewDirStore(t.TempDir())
	doc, k, err := NewKeyFile(NewPassphrase("owned test passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Put(KeyFileKey, doc, CreateOnly); err != nil {
		t.Fatal(err)
	}
	v := New(st, nil).WithKeys(k)
	content := []byte(strings.Repeat("orOS stick ", 100000))
	name := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(name, content, 0o644); err != nil {
		t.Fatal(err)
	}
	buf, n, err := ReadOwned(name)
	if err != nil || n != len(content) || cap(buf) != SealHead+n+SealTail {
		t.Fatalf("%d %d %v", n, cap(buf), err)
	}
	start := &buf[:cap(buf)][0]
	r := &Remote{Files: map[string]Entry{}}
	e, err := v.UploadOwned(r, buf, n, "application/octet-stream")
	if err != nil {
		t.Fatal(err)
	}
	if want := NewEntry(content, "application/octet-stream", v.now()); e.H != want.H || *e.S != *want.S {
		t.Fatalf("%+v", e)
	}
	env, _, err := st.Get(k.ObjectKey(e.H))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := k.Open(env); err != nil || !bytes.Equal(got, content) {
		t.Fatalf("the object does not open to the content: %v", err)
	}
	if &buf[:cap(buf)][0] != start {
		t.Fatal("the buffer moved")
	}
	// The same content again is not sent again, and the buffer is left.
	buf2, n2, _ := ReadOwned(name)
	if e2, err := v.UploadOwned(r, buf2, n2, ""); err != nil || e2.H != e.H {
		t.Fatal(err)
	}
	if !bytes.Equal(buf2[SealHead:SealHead+n2], content) {
		t.Fatal("a content already stored was sealed anyway")
	}
	if _, err := v.UploadOwned(r, make([]byte, 3), 3, ""); err == nil {
		t.Fatal("sealed without room")
	}
}
