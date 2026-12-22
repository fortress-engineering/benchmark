package domain

import (
	"strconv"
	"testing"
)

func TestWorkflowDeepReconvergingGraph(t *testing.T) {
	graph := make(Dependencies)
	jobs := make(WorkItems)
	for i := 0; i < 1000; i++ {
		id := strconv.Itoa(i)
		graph[id] = make(map[string]bool)
		jobs[id] = &WorkItem{Status: "waiting"}
		for step := 1; step <= 2 && i >= step; step++ {
			if f := graph.Require(id, strconv.Itoa(i-step)); f != "" {
				t.Fatal(f)
			}
		}
	}
	if f := graph.Require("0", "999"); f != "cycle" {
		t.Fatal(f)
	}
	plan := graph.Plan()
	for i := 0; i < 1000; i++ {
		got := plan[strconv.Itoa(i)]
		want := JobMetrics{min(2, i), i, i, 999 - i}
		if got != want {
			t.Fatalf("job %d: got %+v want %+v", i, got, want)
		}
	}
	jobs["501"].Status = "succeeded"
	impact := graph.Impact("500", jobs)
	if len(impact) != 499 || impact["502"] != (JobImpact{"waiting", 502, 1}) {
		t.Fatal(len(impact), impact["502"])
	}
}

func TestRetryBudgetAndBackoff(t *testing.T) {
	for i, want := range []int{1, 2, 4, 8, 16, 30, 30, 30, 30, 30, 30, 0} {
		job := WorkItem{Status: "leased", Ready: 1, Attempts: i + 1}
		lease := WorkLease{Status: "active"}
		job.Retry(&lease, "transient", 1, 12)
		if job.Ready != 1+want || (job.Status == "dead") != (want == 0) {
			t.Fatalf("attempt %d: %+v", i+1, job)
		}
	}
}
