package wire

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRevisionBounds(t *testing.T) {
	name := filepath.Join(t.TempDir(), "store")
	for _, version := range []int{1, 2} {
		s := snapshot{Format: version, Revision: ^uint64(0), Payload: []byte("receipt")}
		s.Digest = s.checksum(name)
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name+".json", raw, 0600); err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted revision wrap in format %d", version)
				}
			}()
			prior := load(name)
			if version == 1 {
				t.Fatal("legacy revision accepted")
			}
			commit(name, prior, []byte("next"), envelope{})
		}()
		still, err := os.ReadFile(name + ".json")
		if err != nil || !bytes.Equal(raw, still) {
			t.Fatal("prior snapshot changed")
		}
	}
}
