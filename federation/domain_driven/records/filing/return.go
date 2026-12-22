package filing

import (
	"fmt"
	"sort"
	"strings"
)

type taxReturn struct {
	Period, Protocol, Serial                  int
	Preparer, Parent, Status, Reason, Payload string
	Items                                     map[string]*item
}

type item struct {
	Kind, Key, Status string
	A, B              int64
}

type observation struct {
	Company string
	Period  int
	Final   bool
	A, B    int64
}

func (r *taxReturn) include(id, kind, key, company string, observe func() (observation, string)) string {
	if r.Status != "draft" {
		return "conflict"
	}
	switch kind {
	case "wages", "imports", "clearing", "credit":
	default:
		return "invalid"
	}
	for _, i := range r.Items {
		if i.Status == "included" && i.Kind == kind && i.Key == key {
			return "duplicate"
		}
	}
	fact, err := observe()
	if err != "" {
		return err
	}
	if !fact.Final {
		return "waiting"
	}
	if kind == "wages" && fact.Company != company {
		return "mismatch"
	}
	if (kind == "wages" || kind == "clearing") && fact.Period != r.Period {
		return "mismatch"
	}
	if fact.A < 0 || fact.A > 1_000_000_000_000 || fact.B < 0 || fact.B > 1_000_000_000_000 {
		return "invalid"
	}
	if r.Protocol == 1 && (kind == "credit" || fact.A > 999_999_999 || fact.B > 999_999_999) {
		return "upgrade"
	}
	r.Items[id] = &item{Kind: kind, Key: key, Status: "included", A: fact.A, B: fact.B}
	return ""
}

func (r *taxReturn) remove(id string) string {
	i := r.Items[id]
	if i.Status != "included" || r.Status != "draft" {
		return "conflict"
	}
	i.Status = "removed"
	return ""
}

func (r *taxReturn) void() string {
	if r.Status != "draft" && r.Status != "rejected" {
		return "conflict"
	}
	r.Status = "void"
	return ""
}

func (r *taxReturn) included() []string {
	var ids []string
	for id, i := range r.Items {
		if i.Status == "included" {
			ids = append(ids, id)
		}
	}
	return ids
}

func optional(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func (r *taxReturn) envelope(senderID string, ids []string) string {
	sort.Slice(ids, func(a, b int) bool {
		left, right := r.Items[ids[a]], r.Items[ids[b]]
		if left.Kind == right.Kind {
			return left.Key < right.Key
		}
		return left.Kind < right.Kind
	})
	var out strings.Builder
	fmt.Fprintf(&out, "%d,%s,%d,%d,%s,%d", r.Protocol, senderID, r.Serial, r.Period, optional(r.Parent), len(ids))
	for _, id := range ids {
		i := r.Items[id]
		fmt.Fprintf(&out, ";%s,%s,%d,%d", i.Kind, i.Key, i.A, i.B)
		if r.Protocol == 2 {
			out.WriteString("," + id)
		}
	}
	return out.String()
}

func (r *taxReturn) sign(actor, officer string, authorize func(int) string) string {
	if r.Status != "submitted" {
		return "conflict"
	}
	if actor != officer {
		return "denied"
	}
	if err := authorize(len(r.included())); err != "" {
		return err
	}
	r.Status = "signed"
	return ""
}

func (r *taxReturn) send(deliver func(serial, protocol int, payload string) string) string {
	if r.Status != "signed" {
		return "conflict"
	}
	if err := deliver(r.Serial, r.Protocol, r.Payload); err != "" {
		return err
	}
	r.Status = "pending"
	return ""
}

type total struct {
	Count int
	A, B  int64
}

func (r *taxReturn) totals() map[string]total {
	totals := make(map[string]total)
	for _, i := range r.Items {
		if i.Status != "included" {
			continue
		}
		t := totals[i.Kind]
		t.Count++
		t.A += i.A
		t.B += i.B
		totals[i.Kind] = t
	}
	return totals
}
