package plant

import (
	"strconv"
	"testing"

	"network/application"
)

func TestRevisionLimitsAndCapacity(t *testing.T) {
	f := New()
	expect := func(got, want application.Status) {
		t.Helper()
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	expect(f.Advance(365001), "stale")
	expect(f.Draft("r", "product", "designer", 601), "invalid")
	expect(f.Draft("r", "product", "designer", 600), "ok")
	expect(f.Approve("r", "auditor"), "empty")
	for i := 1; i <= 17; i++ {
		key := strconv.Itoa(i)
		status := f.AddIngredient(key, "r", Ingredient{SKU: key, Units: 100, Price: 100000, Shrinkage: 5000})
		if i == 17 {
			expect(status, "limit")
		} else {
			expect(status, "ok")
		}
	}
	expect(f.Approve("r", "auditor"), "ok")
	expect(f.Roster("s", "site", "crew", 1, 600000, 1000000), "ok")
	expect(f.Roster("x", "other", "crew", 1, 600000, 1000000), "duplicate")
	expect(f.Plan("j", "r", "s", 1001, 1, "p"), "invalid")
	expect(f.Plan("j", "r", "s", 1000, 1, "p"), "ok")
	expect(f.Plan("k", "r", "s", 1, 1, "p"), "capacity")
	expect(f.ScrapPlan("j", "p"), "ok")
	expect(f.Plan("k", "r", "s", 1000, 1, "p"), "ok")
	expect(f.Draft("v", "product", "designer", 1), "ok")
	expect(f.AddIngredient("i", "v", Ingredient{SKU: "new", Units: 1, Price: 1}), "ok")
	expect(f.Approve("v", "auditor"), "ok")
	expect(f.Plan("z", "r", "s", 1, 1, "p"), "conflict")
	lines, s := f.Standard("r", 1000)
	expect(s, "ok")
	j := f.Jobs["k"]
	if len(lines) != 16 || lines["1"].Cost != 15000000000 || j.StandardLabor != 600000000000 || j.Needs["1"].Required != 150000 {
		t.Fatal("frozen costs", lines, j)
	}
}

func TestFailedQualityBooksEntireCostAsLoss(t *testing.T) {
	f := New()
	f.Shifts["s"] = &Shift{Team: "team", Site: "site", Rate: 3}
	f.Jobs["j"] = &Job{Shift: "s", Planner: "p", Status: "testing", Yield: 196, FinishDay: 1, ActualMinutes: 10, MaterialCost: 41}
	if f.Sample("x", "j", "i", 49, 1) != "ok" || f.Sample("y", "j", "i", 148, 0) != "excess" || f.Verdict("j", "q") != "ok" {
		t.Fatal("quality threshold")
	}
	v, status := f.Variance("j")
	if status != "ok" || v.Loss != 71 || v.UnitCost != 0 || v.Remainder != 0 || f.Post("e", "j", "b") != "ok" {
		t.Fatal(status, v)
	}
	a := f.Journal["e"]
	if a.Inventory != 0 || a.Loss != v.Actual || a.Loss != a.Materials+a.Labor || f.Post("e2", "j", "b") != "duplicate" {
		t.Fatal(a)
	}
}
