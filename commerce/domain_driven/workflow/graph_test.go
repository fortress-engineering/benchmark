package workflow

import (
	"network/decision"
	"strconv"
	"testing"
)

func TestDeepPlanAndRedundantEdges(t *testing.T) {
	c := New()
	c.Draft("run", "lane", "owner", true)
	for i := 0; i < 1000; i++ {
		id := strconv.Itoa(i)
		if d := c.Add(id, "run", Action{"dock", id}, 1, 1, 1, 1000); d != decision.OK {
			t.Fatal(id, d)
		}
		if i > 0 {
			if d := c.Dependency(id, strconv.Itoa(i-1), false); d != decision.OK {
				t.Fatal(id, d)
			}
		}
	}
	if d := c.Dependency("999", "0", false); d != decision.OK {
		t.Fatal(d)
	}
	if d := c.Dependency("0", "999", false); d != "cycle" {
		t.Fatal(d)
	}
	r := c.Runs["run"]
	plan := r.Plan("")
	if plan["999"] != (Position{2, 999, 999, 0}) || plan["0"].Descendants != 999 {
		t.Fatal(plan["999"], plan["0"])
	}
	if d := c.Dependency("998", "997", true); d != decision.OK {
		t.Fatal(d)
	}
	impact := r.Plan("0")
	if len(impact) != 998 || impact["999"] != (Position{2, 2, 1, 0}) {
		t.Fatal(len(impact), impact["999"])
	}
}
