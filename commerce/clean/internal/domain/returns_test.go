package domain

import "testing"

func TestAllocationCarriesFractionalComponents(t *testing.T) {
	o := Order{Units: 3, Amount: 4, Tax: 2}
	if _, f := o.Allocate(Request{Units: 1}); f != "dust" || o.Allocated != 0 {
		t.Fatalf("dust charged: %+v (%s)", o, f)
	}
	for _, units := range []int{2, 1} {
		r, f := o.Allocate(Request{Units: units})
		if f != "" || r.Gross != 2 || r.Tax != 1 {
			t.Fatalf("unexpected allocation %+v (%s)", r, f)
		}
	}
	if _, f := o.Allocate(Request{Units: 1}); f != Shortage {
		t.Fatal(f)
	}
}
