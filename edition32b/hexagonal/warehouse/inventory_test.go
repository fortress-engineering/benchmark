package warehouse

import "testing"

func TestFrozenInspectionAndReplay(t *testing.T) {
	i := New()
	i.Open("a", 10)
	i.Open("b", 1)
	d := Delivery{Ref: "o", Site: "a", SKU: "x", Units: 4}
	i.Receive("p", "a", "x", 6)
	i.Reserve("r", "a", "x", 5)
	if i.Move("a", "b", "x", 2) != "shortage" {
		t.Fatal("reserved inventory moved")
	}
	if i.Dock("p", d) != "ok" || i.Facilities["a"].Space != 0 {
		t.Fatal("quarantine")
	}
	i.Restrict("a", "frozen")
	if i.Dispatch("r") != "frozen" || i.Cancel("r") != "ok" {
		t.Fatal("frozen cancellation")
	}
	if i.Inspect("p", "scrap", "q") != "ok" || i.Dock("p", d) != "ok" {
		t.Fatal("frozen inspection")
	}
	f := i.Facilities["a"]
	if f.Space != 4 || f.Items["x"] != (Stock{Saleable: 6, Scrapped: 4}) {
		t.Fatal(f)
	}
}
