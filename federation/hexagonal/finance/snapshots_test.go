package finance

import (
	"network/group/finance/charter"
	"testing"
)

type alternate struct{ charter.Journal }

func TestJournalPortSurvivesCommit(t *testing.T) {
	r := charter.New(alternate{make(journal)})
	key := charter.Request{Consumer: "bank", ID: "draw"}
	want := charter.Signature{Day: 4}
	r.Receipts.Append(key, want)
	for _, version := range []int{1, 2} {
		r.Generation = version
		stored := loadRegistry(saveRegistry(r))
		if got, ok := stored.Receipts.Lookup(key); !ok || got != want {
			t.Fatal(version, got)
		}
	}
}
