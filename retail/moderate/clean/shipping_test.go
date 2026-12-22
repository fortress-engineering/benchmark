package main

import "testing"

func routed(t *testing.T) func(Command) (string, State) {
	apply := reserve(t)
	apply(Command{Op: "pay", ID: "one"})
	code, state := apply(Command{Op: "route", ID: "one", Country: "US", Region: "CA", Locale: "en"})
	if code != "ok" || state.Routes["one"].Area != "California" {
		t.Fatal(code, state)
	}
	return apply
}
func TestSplitShipment(t *testing.T) {
	apply := routed(t)
	for _, x := range []struct {
		op, key string
		n       int
		code    string
	}{
		{"pack", "A", 4, "ok"}, {"pack", "B", 8, "capacity"}, {"pack", "A", 7, "duplicate"}, {"ship", "", 0, "incomplete"},
		{"pack", "B", 7, "ok"}, {"unpack", "A", 0, "ok"}, {"unpack", "A", 0, "unknown_parcel"}, {"pack", "C", 4, "ok"}, {"ship", "", 0, "ok"}, {"unpack", "C", 0, "conflict"},
	} {
		if code, _ := apply(Command{Op: x.op, ID: "one", Parcel: x.key, Units: x.n}); code != x.code {
			t.Fatal(x, code)
		}
	}
}
