package rental

import (
	"testing"

	"network/application"
)

func TestForwardCalendar(t *testing.T) {
	r := New()
	r.Classes["x"] = &Class{Interval: 30}
	r.Assets["B"] = &Asset{Class: "x", Site: "s", Status: "available", Commission: 1, LastInspection: 1}
	r.Assets["A"] = &Asset{Class: "x", Site: "s", Status: "available", Commission: 1, LastInspection: 1}
	r.Rates["t"] = &Rate{Class: "x", Daily: 20}
	r.Renters["r"] = &Renter{Insurance: 30, Escrow: 100}
	find := func(day int, want string) {
		t.Helper()
		offer, s := r.Find("t", "s", day, 1)
		if s != application.OK || offer.Asset != want {
			t.Fatal(day, s, offer)
		}
	}
	find(2, "A")
	if r.Book("first", "A", "t", "r", 1, 2) != application.OK || r.Book("next", "A", "t", "r", 4, 2) != application.OK {
		t.Fatal("reservations")
	}
	find(3, "A")
	find(4, "B")
	if r.Extend("first", 2) != "busy" || r.Extend("first", 1) != application.OK || r.Renters["r"].Available() != 0 {
		t.Fatal("extension")
	}
	r.Advance(6)
	if r.Retire("A", "owner", 0) != "busy" || r.Cancel("first", "r") != application.OK || r.Renters["r"].Held != 40 {
		t.Fatal("missed pickup")
	}
}
