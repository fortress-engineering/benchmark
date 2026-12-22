package domain

import (
	"fmt"
	"testing"
)

func TestRecipeBoundsAndRoster(t *testing.T) {
	r := Recipe{SKU: "item", Minutes: 600, Status: "draft", Components: make(map[string]Ingredient)}
	for i := 0; i < 17; i++ {
		id := fmt.Sprint(i)
		want := Fault("")
		if i == 16 {
			want = "limit"
		}
		if f := r.Add(id, Ingredient{SKU: id, Units: 100, Price: 100000, Shrinkage: 5000}); f != want {
			t.Fatal(i, f)
		}
	}
	if f := r.Activate("reviewer", nil); f != "" {
		t.Fatal(f)
	}
	if _, f := r.Standard(1001); f != Invalid {
		t.Fatal(f)
	}
	roster := Roster{Day: 1, Free: 600000, Rate: 1000000}
	j := Job{Target: 1000, Due: 1, Planner: "planner"}
	if f := roster.Schedule(1, r, &j); f != "" || roster.Free != 0 {
		t.Fatal(f, roster)
	}
	if j.Requirements["0"].Cost != 15000000000 {
		t.Fatal(j.Requirements["0"])
	}
	if f := j.Cancel("planner", &roster); f != "" || roster.Free != 600000 {
		t.Fatal(f, roster)
	}
}

func TestInspectionCutoffsAndWasteCost(t *testing.T) {
	for _, tc := range []struct {
		yield, tested, defects int
		status                 string
	}{
		{200, 50, 1, "released"}, {196, 49, 1, "waste"}, {201, 51, 0, "released"},
	} {
		j := Job{Status: "testing", Yield: tc.yield, MaterialCost: 17, Rate: 3, ActualMinutes: 5, FinishDay: 1}
		if f := j.Sample(Sample{Inspector: "a", Tested: tc.tested - 1, Defects: tc.defects}, "team"); f != "" {
			t.Fatal(f)
		}
		if f := j.Verdict("sign", "team"); f != "sample" {
			t.Fatal(f)
		}
		if f := j.Sample(Sample{Inspector: "b", Tested: 1}, "team"); f != "" {
			t.Fatal(f)
		}
		if f := j.Verdict("a", "team"); f != Forbidden {
			t.Fatal(f)
		}
		if f := j.Verdict("sign", "team"); f != "" || j.Status != tc.status {
			t.Fatal(f, j)
		}
		if j.Status == "waste" {
			v, f := j.Variance()
			if f != "" || v.Loss != 32 || v.UnitCost != 0 {
				t.Fatal(v, f)
			}
			e, f := j.Post("entry", "job", "audit", "team", 2)
			if f != "" || e.Loss != e.Materials+e.Labor || e.Inventory != 0 {
				t.Fatal(e, f)
			}
		}
	}
}
