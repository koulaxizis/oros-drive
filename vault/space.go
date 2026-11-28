package vault

// Space is the cloud account's storage: what it uses in all and what it
// may hold (0 = not known, e.g. a WebDAV server that does not say).
type Space struct {
	Used  int64 `json:"used"`
	Total int64 `json:"total,omitempty"`
}

// SpaceReader is a Store that can tell its account's space (the
// settings page's "Space in Dropbox").
type SpaceReader interface {
	Space() (Space, error)
}
