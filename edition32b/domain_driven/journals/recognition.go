package journals

import "network/decision"

type Source struct {
	Kind, Reference string
	Value           int
}

type Evidence interface {
	Value(kind, ref string) (int, decision.Code)
}

func (s Source) namespace() string {
	if s.Kind == "refund" || s.Kind == "payout" {
		return "payment"
	}
	return s.Kind
}

func (r Register) Attach(id, kind, ref string, peer Evidence) decision.Code {
	j := r.Entries[id]
	if d := j.require("submitted"); d != decision.OK {
		return d
	}
	if j.Reason != "ordinary" || j.Source.Kind != "" {
		return decision.Conflict
	}
	switch kind {
	case "build", "sale", "service", "payout", "refund":
	default:
		return decision.Invalid
	}
	s := Source{Kind: kind, Reference: ref}
	for _, other := range r.Entries {
		if other.Source.Reference == ref && other.Source.namespace() == s.namespace() {
			return decision.Duplicate
		}
	}
	amount, d := peer.Value(kind, ref)
	if d != decision.OK {
		return d
	}
	for _, net := range j.Preview() {
		if net > 0 {
			s.Value += net
		}
	}
	if amount != s.Value {
		return "mismatch"
	}
	j.Source = s
	return decision.OK
}
