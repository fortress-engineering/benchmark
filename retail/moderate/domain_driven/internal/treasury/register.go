// Package treasury owns export batches and their delivery queue.
// A statement can appear in at most one batch, even after delivery.
package treasury

import (
	"maps"
	"slices"
)

type Batch struct {
	Site, Clerk, Auditor, Status string
	Refs                         []string
	Value                        int
}

type Register struct {
	batches  map[string]Batch
	messages map[string]Message
}

func Open() *Register {
	return &Register{make(map[string]Batch), make(map[string]Message)}
}

func (r *Register) Snapshot() (map[string]Batch, map[string]Message) {
	batches := maps.Clone(r.batches)
	for k, b := range batches {
		b.Refs = slices.Clone(b.Refs)
		batches[k] = b
	}
	return batches, maps.Clone(r.messages)
}

func (r *Register) BatchSite(key string) (string, bool) {
	b, found := r.batches[key]
	return b.Site, found
}

func (r *Register) Start(key, site, clerk string) string {
	if key == "" {
		return "invalid"
	}
	if _, found := r.batches[key]; found {
		return "duplicate"
	}
	r.batches[key] = Batch{Site: site, Clerk: clerk, Status: "open", Refs: []string{}}
	return "ok"
}

func (r *Register) Amend(key, actor, statement string, attach bool, lookup func(string) (int, bool)) string {
	b := r.batches[key]
	if b.Status != "open" {
		return "conflict"
	}
	if actor != b.Clerk {
		return "forbidden"
	}
	amount, exists := lookup(statement)
	if !exists {
		return "missing"
	}
	if attach {
		for _, used := range r.batches {
			if slices.Contains(used.Refs, statement) {
				return "duplicate"
			}
		}
		b.Refs = append(b.Refs, statement)
		b.Value += amount
	} else {
		pos := slices.Index(b.Refs, statement)
		if pos < 0 {
			return "missing"
		}
		b.Refs = slices.Delete(b.Refs, pos, pos+1)
		b.Value -= amount
	}
	r.batches[key] = b
	return "ok"
}

func (r *Register) Certify(key, actor string, amount int) string {
	b := r.batches[key]
	if b.Status != "open" {
		return "conflict"
	}
	if actor == b.Clerk {
		return "forbidden"
	}
	if len(b.Refs) == 0 {
		return "incomplete"
	}
	if b.Value != amount {
		return "mismatch"
	}
	b.Auditor, b.Status = actor, "sealed"
	r.batches[key] = b
	return "ok"
}

func (r *Register) Totals(site string) (exported, pending int) {
	for _, b := range r.batches {
		if b.Site == site && b.Status == "exported" {
			exported += b.Value
		}
	}
	for _, m := range r.messages {
		if m.Status != "delivered" && r.batches[m.Batch].Site == site {
			pending++
		}
	}
	return
}
