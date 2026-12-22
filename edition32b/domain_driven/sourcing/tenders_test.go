package sourcing

import (
	"network/decision"
	"testing"
)

func TestAwardReassessesEligibleOffers(t *testing.T) {
	desk := New()
	desk.Plans["p"] = &Plan{SKU: "sku", Observation: Observation{Observed: 1, Recommended: 5}}
	desk.Solicit("t", "p", "buyer", 5, 2, 1)
	for _, id := range []string{"expired", "a", "B", "late", "costly"} {
		expiry, price, arrival := 4, 10, 4
		switch id {
		case "expired":
			expiry, price = 2, 1
		case "late":
			arrival = 5
		case "costly":
			price, arrival = 11, 3
		}
		desk.Enroll(id, "domestic", 100, 9)
		desk.Sign(id, Agreement{Vendor: id, SKU: "sku", Price: 11, Lot: 1, Expiry: expiry}, 1)
		if d := desk.Bid(id, "t", id, price, arrival, 2); d != decision.OK {
			t.Fatal(id, d)
		}
	}
	if q, _ := desk.Rank("t", 2, nil); q.ID != "expired" {
		t.Fatal(q)
	}
	if q, _ := desk.Rank("t", 3, nil); q.ID != "B" {
		t.Fatal(q)
	}
	desk.Vendors["a"].SetSuspended(true)
	if a, d := desk.Award("t", "judge", 3, Delinquencies{"B": true}); d != decision.OK || a.ID != "late" {
		t.Fatal(a, d)
	}
	if desk.Vendors["late"].Exposure != 50 {
		t.Fatal("wrong commitment")
	}
}
