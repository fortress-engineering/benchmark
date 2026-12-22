package scheduler

import (
	"network/application"
	"strconv"
	"testing"
)

func TestDeepRedundantGraph(t *testing.T) {
	o := New()
	o.AddLane("L", 1, 1, 1, 1000)
	o.Draft("run", "L", "owner")
	for i := 0; i < 1000; i++ {
		id := strconv.Itoa(i)
		if o.Task(id, "run", "sale", id, 1, 1) != application.OK {
			t.Fatal(i)
		}
		for k := 1; k <= 2 && i >= k; k++ {
			if o.Dependency(id, strconv.Itoa(i-k), false) != application.OK {
				t.Fatal(i, k)
			}
		}
	}
	if o.Dependency("0", "999", false) != "cycle" {
		t.Fatal("cycle accepted")
	}
	p := o.Plan(o.Runs["run"])
	if *p["501"] != (Position{2, 501, 501, 498}) {
		t.Fatal(*p["501"])
	}
	if o.Dependency("999", "998", true) != application.OK {
		t.Fatal("detach")
	}
	impact := o.Impact("0")
	if len(impact) != 999 || impact["999"] != (Consequence{"waiting", 998, 1}) {
		t.Fatal(impact["999"])
	}
}
