package depot

import (
	"strconv"
	"testing"

	"network/application"
)

type orderFacts struct{ remaining int }

func (o orderFacts) Entitlement(order string) (Entitlement, application.Status) {
	return Entitlement{SKU: "x", Remaining: o.remaining}, application.OK
}

func TestLifetimeSlotsAndCoverage(t *testing.T) {
	d := New()
	check := func(got, want application.Status) {
		t.Helper()
		if got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	check(d.Policy("p", "x", 20, 1, 3651, 2), "invalid")
	check(d.Policy("p", "x", 20, 1, 1, 20), "invalid")
	check(d.Policy("p", "x", 20, 1, 1, 2), "ok")
	stock := orderFacts{2}
	check(d.Enroll("v", "o", "p", "a", stock), "ok")
	check(d.Enroll("old", "o", "p", "a", stock), "ok")
	check(d.RetireDevice("old", "a"), "ok")
	check(d.Enroll("new", "o", "p", "a", stock), "shortage")
	check(d.Retire("p"), "ok")
	check(d.Advance(2), "ok")
	check(d.Ticket("t", "v", "s", "a", "", orderFacts{1}), "review")
	check(d.Ticket("t", "v", "s", "a", "", stock), "ok")
	check(d.Diagnose("t", "wear", "b", 3), "ok")
	check(d.Part("bad", "t", "p", 10001, 1), "invalid")
	for n := 0; n < 20; n++ {
		check(d.Part(strconv.Itoa(n), "t", "p", 10000, 100000), "ok")
	}
	check(d.Remove("0"), "ok")
	check(d.Part("extra", "t", "p", 1, 1), "limit")
	check(d.Advance(3), "ok")
	check(d.Consent("t", "a", 18_999_999_983), "ok")
	check(d.Remove("1"), "conflict")
	if d.Devices["v"].Remaining != 20 {
		t.Fatal("early benefit consumption")
	}

	check(d.Recall("r", "x", "s", 3), "ok")
	check(d.Enroll("u", "o", "p", "a", orderFacts{3}), "conflict")
}

func TestRecallOverridesExpiryAndDamage(t *testing.T) {
	d := New()
	stock := orderFacts{1}
	for _, s := range []application.Status{
		d.Policy("p", "x", 20, 1, 1, 2), d.Enroll("v", "o", "p", "a", stock), d.Advance(3),
		d.Recall("r", "x", "s", 3), d.Ticket("t", "v", "s", "a", "r", stock), d.Lift("r"),
		d.Diagnose("t", "damage", "b", 100), d.Consent("t", "a", 0), d.Bench("b", "s", 3, 1, "b"),
		d.Schedule("t", "b"), d.Complete("t", "b"),
	} {
		if s != application.OK {
			t.Fatalf("unexpected %s", s)
		}
	}
	v := d.Devices["v"]
	if v.Remaining != 20 || v.Claims != 0 || !d.Recalls["r"].Applied["v"] {
		t.Fatal(v)
	}
}
