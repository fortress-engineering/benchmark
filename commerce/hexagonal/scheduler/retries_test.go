package scheduler

import (
	"strconv"
	"testing"

	"network/application"
)

func TestBackoffAndFreshBudget(t *testing.T) {
	o := New()
	o.AddLane("L", 1, 1, 8, 1)
	o.Draft("R", "L", "owner")
	o.Task("J", "R", "dock", "D", 1, 1)
	o.Publish("R", "owner")
	o.Register("W", "L", "all", 200)
	j := o.Jobs["J"]
	for i, delay := range []int{1, 2, 4, 8, 16, 30, 30, 0} {
		lease := strconv.Itoa(i)
		if o.Claim(lease, "J", "W") != application.OK || o.Fail(lease, "W", "transient") != application.OK {
			t.Fatal(i)
		}
		if j.Ready != o.Today+delay || j.Attempts != i+1 {
			t.Fatal(i, j)
		}
		if delay > 0 {
			o.Advance(j.Ready)
		}
	}
	if j.Status != "dead" || o.Redrive("J", "W", o.Today) != application.Forbidden || o.Redrive("J", "owner", o.Today) != application.Forbidden {
		t.Fatal(j)
	}
	if o.Redrive("J", "independent", o.Today) != application.OK || j.Redrives != 1 || j.Attempts != 0 || j.Status != "waiting" {
		t.Fatal(j)
	}
}
