package wire

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

// V1 stores checksummed opaque bytes. V2 also binds the authority,
// generation and payload together. Storage is a private local
// transport, not an authenticated external input.
type snapshot struct {
	Format   int
	Revision uint64 `json:",omitempty"`
	Payload  []byte
	Digest   string
}

func (s snapshot) checksum(name string) string {
	if s.Format == 1 {
		return fmt.Sprintf("%x", sha256.Sum256(s.Payload))
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s/%d/%d/", name, s.Format, s.Revision)
	h.Write(s.Payload)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func load(name string) snapshot {
	raw, e := os.ReadFile(name + ".json")
	if os.IsNotExist(e) {
		return snapshot{}
	}
	must(e)
	var s snapshot
	must(json.Unmarshal(raw, &s))
	if s.Format == 1 {
		if s.Revision != 0 {
			panic("unexpected legacy revision")
		}
		s.Revision = 1
	}
	if s.Revision == 0 || s.Digest != s.checksum(name) || (s.Format != 1 && s.Format != 2) {
		panic("invalid snapshot")
	}
	return s
}

func commit(name string, previous snapshot, next []byte, env envelope) {
	if previous.Revision == ^uint64(0) {
		panic("revision exhausted")
	}
	version := 2
	if env.Format == 1 && previous.Format < 2 {
		version = 1
	}
	s := snapshot{Format: version, Revision: previous.Revision + 1, Payload: next}
	if version == 1 {
		s.Revision = 0
	}
	s.Digest = s.checksum(name)
	data, e := json.Marshal(s)
	must(e)
	// A stale stage cannot be observed by readers. The next owner rewrites
	// it under the same stable lock before any attempt at installation.
	tmp := name + ".stage"
	f, e := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	must(e)
	_, e = f.Write(data)
	must(e)
	must(f.Sync())
	must(f.Close())
	interrupt(env, "prepared", 74)
	must(os.Rename(tmp, name+".json"))
	syncDirectory()
	interrupt(env, "after", 75)
}
