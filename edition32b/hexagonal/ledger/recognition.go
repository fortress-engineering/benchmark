package ledger

import "network/application"

// Evidence supplies original values independently of subsequent collections,
// benefit payments, or restitution.
type Evidence interface {
	BuildCost(id string) (materials, labor int, status application.Status)
	SaleBase(id string) (int, application.Status)
	ServiceTotal(id string) (int, application.Status)
	Transfer(id string) (Payment, application.Status)
}

type Payment struct {
	Kind, Status string
	Amount       int
}

type Source struct {
	Kind, Reference string
	Value           int
}

func namespace(kind string) string {
	switch kind {
	case "build", "sale", "service":
		return kind
	case "payout", "refund":
		return "payment"
	}
	return ""
}

func recognize(kind, ref string, e Evidence) (int, application.Status) {
	switch kind {
	case "build":
		materials, labor, s := e.BuildCost(ref)
		return materials + labor, s
	case "sale":
		return e.SaleBase(ref)
	case "service":
		return e.ServiceTotal(ref)
	case "payout", "refund":
		p, s := e.Transfer(ref)
		if s != application.OK {
			return 0, s
		}
		if p.Kind != kind {
			return 0, "mismatch"
		}
		if p.Status != "settled" && p.Status != "reversed" {
			return 0, application.Waiting
		}
		return p.Amount, application.OK
	}
	return 0, application.Invalid
}

func (b *Books) Attach(id, ref, kind string, e Evidence) application.Status {
	j := b.Journals[id]
	if j == nil {
		return application.Missing
	}
	if j.Status != "submitted" || j.Reason != "ordinary" || j.Source.Kind != "" {
		return application.Conflict
	}
	space := namespace(kind)
	if space == "" {
		return application.Invalid
	}
	for _, other := range b.Journals {
		if other.Source.Reference == ref && namespace(other.Source.Kind) == space {
			return application.Duplicate
		}
	}
	value, s := recognize(kind, ref, e)
	if s != application.OK {
		return s
	}
	positive := 0
	for _, v := range b.Preview(j) {
		if v > 0 {
			positive += v
		}
	}
	if positive != value {
		return "mismatch"
	}
	j.Source = Source{Kind: kind, Reference: ref, Value: value}
	return application.OK
}
