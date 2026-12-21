package vault

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// DQ-1 (orOS image tools study P12, Chris 2026-12-21; koulaxizis/oros
// Bible Part IX DQ-1): orOS can see what each computer's orOS Drive
// still has to send up, and ask for a file first.
//
// What Drive still has to send rides in the manifest it writes anyway
// (no write of its own): the top-level field "queue" maps a computer
// (Drive/<device>) to
//
//	{"t": <ms>, "n": <files left>, "b": <bytes left>, "next": [{"p": <vault path>, "s": <size>}]}
//
// with at most QueueNext names, smallest first as they go. Drive
// rewrites only its own computer's entry; the others stay as read.
//
// What orOS asks for first is vault/want.json, sealed like the
// manifest, written only by orOS: {"ver": 1, "want": {<vault path>: <ms asked>}}.
// Drive only reads it, once per pass; an ask older than WantFor counts
// for nothing. An ask never makes Drive send a file it would not send,
// and never deletes or downloads anything: it only moves the file up
// the queue and lets it skip the CHURN-1 wait.

// WantKey is orOS's "send these first" list next to the manifest.
const WantKey = "want.json"

// WantFor is how long an ask counts.
const WantFor = time.Hour

// QueueNext is how many waiting names one computer lists.
const QueueNext = 20

// Wants reads orOS's asks that still count. Nothing there, a list this
// key cannot open, or one that does not parse is no ask: it never
// stops a pass.
func (v *Vault) Wants(now time.Time) map[string]bool {
	if v.keys == nil {
		return nil
	}
	buf, _, err := v.Store.Get(WantKey)
	if err != nil || buf == nil {
		return nil
	}
	plain, err := v.keys.Open(buf)
	if err != nil {
		return nil
	}
	return ParseWants(plain, now)
}

// ParseWants reads want.json's plain text.
func ParseWants(plain []byte, now time.Time) map[string]bool {
	var doc struct {
		Ver  int                        `json:"ver"`
		Want map[string]json.RawMessage `json:"want"`
	}
	if json.Unmarshal(plain, &doc) != nil || doc.Ver != 1 {
		return nil
	}
	out := map[string]bool{}
	for p, raw := range doc.Want {
		var ms float64
		if json.Unmarshal(raw, &ms) != nil || ms <= 0 {
			continue
		}
		at := time.UnixMilli(int64(ms))
		if now.Sub(at) > WantFor || at.Sub(now) > 5*time.Minute {
			continue
		}
		if CheckPath(p) != nil {
			continue
		}
		out[p] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// QueueItem is one waiting file in the manifest's "queue".
type QueueItem struct {
	P string `json:"p"`
	S int64  `json:"s"`
}

// Queue is one computer's entry in the manifest's "queue".
type Queue struct {
	T    int64       `json:"t"`
	N    int         `json:"n"`
	B    int64       `json:"b"`
	Next []QueueItem `json:"next"`
}

// SetQueue writes one computer's entry into the manifest's "queue"
// field (kept in Extra), leaving every other computer's entry as it
// was read. A "queue" that is not an object is replaced.
func (r *Remote) SetQueue(device string, q Queue) {
	if device == "" {
		return
	}
	all := map[string]json.RawMessage{}
	if raw, ok := r.Extra["queue"]; ok {
		if json.Unmarshal(raw, &all) != nil || all == nil {
			all = map[string]json.RawMessage{}
		}
	}
	if q.Next == nil {
		q.Next = []QueueItem{}
	}
	if len(q.Next) > QueueNext {
		q.Next = q.Next[:QueueNext]
	}
	one, err := marshalPlain(q)
	if err != nil {
		return
	}
	all[device] = one
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := marshalPlain(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(all[k])
	}
	buf.WriteByte('}')
	if r.Extra == nil {
		r.Extra = map[string]json.RawMessage{}
	}
	r.Extra["queue"] = buf.Bytes()
}

// QueueOf reads one computer's entry (ok = false: none).
func (r *Remote) QueueOf(device string) (Queue, bool) {
	var all map[string]Queue
	raw, ok := r.Extra["queue"]
	if !ok || json.Unmarshal(raw, &all) != nil {
		return Queue{}, false
	}
	q, ok := all[device]
	return q, ok
}

// DeviceOf names the computer of a mirrored folder's vault path
// (/internal/Drive/<device>/<folder>/…), "" for any other path.
func DeviceOf(remote string) string {
	rest, ok := strings.CutPrefix(remote, RootPath+"/Drive/")
	if !ok {
		return ""
	}
	dev, _, _ := strings.Cut(rest, "/")
	return dev
}

func marshalPlain(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
