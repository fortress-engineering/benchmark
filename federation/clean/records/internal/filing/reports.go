package filing

import "network/group/records/internal/filing/model"

// Payload returns only the immutable copy assigned a filing serial.
func (b *Book) Payload(id string) (string, string) {
	r := b.Returns[id]
	if r == nil {
		return "", "missing"
	}
	if r.Serial == 0 {
		return "", "conflict"
	}
	return r.Payload, ""
}

type Total struct {
	Count int
	A, B  int64
}

func (b *Book) Totals(id string) (map[string]Total, string) {
	if b.Returns[id] == nil {
		return nil, "missing"
	}
	totals := map[string]Total{}
	for _, item := range b.included(id) {
		t := totals[item.Kind]
		t.Count++
		t.A += item.A
		t.B += item.B
		totals[item.Kind] = t
	}
	return totals, ""
}

func (b *Book) Delta(id string) (map[string]Total, string) {
	r := b.Returns[id]
	if r == nil {
		return nil, "missing"
	}
	if r.Parent == "" || (r.Status != "accepted" && r.Status != "superseded") {
		return nil, "conflict"
	}
	current, _ := b.Totals(id)
	before, _ := b.Totals(r.Parent)
	for kind, prior := range before {
		t := current[kind]
		t.A -= prior.A
		t.B -= prior.B
		current[kind] = t
	}
	return current, ""
}

func (b *Book) Effective(sender string, period int) (string, *model.Return, string) {
	if b.Senders[sender] == nil {
		return "", nil, "missing"
	}
	for id, r := range b.Returns {
		if r.Sender == sender && r.Period == period && r.Status == "accepted" {
			return id, r, ""
		}
	}
	return "", nil, "missing"
}

func (b *Book) Chain(id string) (map[string]*model.Return, string) {
	subject := b.Returns[id]
	if subject == nil {
		return nil, "missing"
	}
	chain := map[string]*model.Return{}
	for key, r := range b.Returns {
		if r.Sender == subject.Sender && r.Period == subject.Period && r.Status != "void" {
			chain[key] = r
		}
	}
	return chain, ""
}
