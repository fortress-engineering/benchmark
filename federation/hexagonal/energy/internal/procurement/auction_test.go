package procurement

import (
	"strconv"
	"testing"
)

type directory map[string]bool

func (d directory) Active(unit string) (bool, string) { return d[unit], "" }

func TestVoidPreservesWithdrawals(t *testing.T) {
	s := New()
	if err := s.Invite(directory{}, "R", "U", "Buyer", 1, 1, 10); err != "conflict" {
		t.Fatal(err)
	}
	if err := s.Invite(directory{"U": true}, "R", "U", "Buyer", 1, 1, 10); err != "" {
		t.Fatal(err)
	}
	if err := s.Offer("A", "R", "Supplier", 1, 11); err != "ceiling" {
		t.Fatal(err)
	}
	if err := s.Offer("A", "R", "Supplier", 1, 10); err != "" {
		t.Fatal(err)
	}
	if err := s.Withdraw("A", "Supplier"); err != "" {
		t.Fatal(err)
	}
	if err := s.Offer("B", "R", "Supplier", 1, 9); err != "" {
		t.Fatal(err)
	}
	if err := s.Void("R", "Supplier"); err != "denied" {
		t.Fatal(err)
	}
	if err := s.Void("R", "Buyer"); err != "" {
		t.Fatal(err)
	}
	if s.Bids["A"].Status != "withdrawn" || s.Bids["B"].Status != "rejected" || s.Rounds["R"].Status != "cancelled" {
		t.Fatal("incorrect void")
	}
}

func TestLargeRemainders(t *testing.T) {
	// Total level volume exceeds 32 bits, with one unit left after floors.
	level := make([]offer, 5000)
	for i := range level {
		level[i] = offer{id: strconv.Itoa(5000 - i), bid: &Bid{Volume: 1000000}}
	}
	apportion(level, 995001, 5000000000)
	if level[0].id != "1" || level[0].bid.Won != 200 {
		t.Fatal("incorrect tie break")
	}
	for _, o := range level[1:] {
		if o.bid.Won != 199 {
			t.Fatal("incorrect floor")
		}
	}
}
