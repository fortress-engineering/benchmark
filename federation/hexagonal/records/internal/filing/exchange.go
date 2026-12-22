package filing

import (
	"fmt"
	"sort"
	"strings"
)

type Bureau interface {
	Receive(id, sender string, serial, protocol int, payload string) string
	Status(id string) (state, reason, failure string)
}

func (b Book) Submit(id string) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "draft" {
		return "conflict"
	}
	var ids []string
	for key, i := range b.Items {
		if i.Return == id && i.Status == "included" {
			ids = append(ids, key)
		}
	}
	if len(ids) == 0 {
		return "empty"
	}
	if len(ids) > 64 {
		return "limit"
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := b.Items[ids[i]], b.Items[ids[j]]
		if left.Kind == right.Kind {
			return left.Key < right.Key
		}
		return left.Kind < right.Kind
	})
	sender := b.Senders[r.Sender]
	sender.LastSerial++
	r.Serial, r.Count = sender.LastSerial, len(ids)
	parent := r.Parent
	if parent == "" {
		parent = "-"
	}
	var payload strings.Builder
	fmt.Fprintf(&payload, "%d,%s,%d,%d,%s,%d", r.Protocol, r.Sender, r.Serial, r.Period, parent, r.Count)
	for _, key := range ids {
		i := b.Items[key]
		fmt.Fprintf(&payload, ";%s,%s,%d,%d", i.Kind, i.Key, i.A, i.B)
		if r.Protocol == 2 {
			fmt.Fprintf(&payload, ",%s", key)
		}
	}
	r.Payload, r.Status = payload.String(), "submitted"
	return ""
}

func (b Book) Payload(id string) (string, string) {
	r := b.Returns[id]
	if r == nil {
		return "", "missing"
	}
	if r.Serial == 0 {
		return "", "conflict"
	}
	return r.Payload, ""
}

func (b Book) Sign(id, mandate, actor string, charter Charter) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "submitted" {
		return "conflict"
	}
	s := b.Senders[r.Sender]
	if s.Officer != actor {
		return "denied"
	}
	if failure := charter.SignReport(id, mandate, actor, s.Unit, r.Count); failure != "" {
		return failure
	}
	r.Status = "signed"
	return ""
}

func (b Book) Send(id string, bureau Bureau) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "signed" {
		return "conflict"
	}
	if failure := bureau.Receive(id, r.Sender, r.Serial, r.Protocol, r.Payload); failure != "" {
		return failure
	}
	r.Status = "pending"
	return ""
}

func (b Book) Poll(id string, bureau Bureau) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "pending" {
		return "conflict"
	}
	state, reason, failure := bureau.Status(id)
	if failure != "" {
		return failure
	}
	switch state {
	case "pending":
		return "waiting"
	case "accepted":
		if r.Parent != "" {
			b.Returns[r.Parent].Status = "superseded"
		}
	case "rejected":
		r.Reason = reason
	default:
		return "corrupt"
	}
	r.Status = state
	return ""
}
