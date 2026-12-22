package transit_test

import (
	"testing"

	"network/group/border/internal/transit"
)

type stockroom struct{ available int }

func (w *stockroom) Reserve(id, site, sku string, units int) string {
	if units > w.available {
		return "shortage"
	}
	w.available -= units
	return ""
}
func (*stockroom) Dispatch(string) string { return "frozen" }
func (*stockroom) Cancel(string) string   { return "" }

func TestIndependentPhysicalShortage(t *testing.T) {
	l := transit.New()
	l.Batches["B"] = &transit.Batch{Site: "A", SKU: "X", Units: 4, Held: 4}
	l.Rights["R"] = &transit.Right{Quota: 4, Held: 4}
	s := &transit.Shipment{Batch: "B", License: "R", Units: 4, Status: "securing"}
	l.Shipments["S"] = s
	w := &stockroom{available: 3}
	if result := l.Reserve("S", w); result != "shortage" || s.Status != "securing" || l.Batches["B"].Held != 4 {
		t.Fatal("physical shortage should preserve the intent")
	}
	w.available++
	if l.Reserve("S", w) != "" || w.available != 0 || l.Depart("S") != "" {
		t.Fatal("failed to load after restocking")
	}
	if result := l.Dispatch("S", w); result != "frozen" || s.Status != "dispatching" || l.Rights["R"].Held != 4 || l.Batches["B"].Sent != 0 {
		t.Fatal("blocked dispatch consumed distribution rights")
	}
}
