package application

import "network/group/projects/internal/delivery"

type Shift struct {
	Company     string
	Wage, Hours int
}
type Journal struct{ Materials, Labor int }
type Transfer struct {
	Principal, Toll int
	Status          string
}
type Sources interface {
	Shift(key string) (Shift, string)
	Journal(key string) (Journal, string)
	Transfer(key string) (Transfer, string)
}

func charge(kind, key, company string, sources Sources) (int, string) {
	switch kind {
	case "labor":
		shift, reason := sources.Shift(key)
		if reason != "" {
			return 0, reason
		}
		if shift.Company != company {
			return 0, "mismatch"
		}
		return shift.Wage * shift.Hours, ""
	case "materials":
		entry, reason := sources.Journal(key)
		if reason != "" {
			return 0, reason
		}
		return entry.Materials + entry.Labor, ""
	case "external":
		payment, reason := sources.Transfer(key)
		if reason != "" {
			return 0, reason
		}
		if payment.Status != "final" {
			return 0, "waiting"
		}
		return payment.Principal + payment.Toll, ""
	default:
		panic("invalid stored activity kind")
	}
}

func (s *Portfolio) Post(id, ref, key string, sources Sources) string {
	if _, ok := s.Costs[id]; ok {
		return "duplicate"
	}
	a := s.Activities[ref]
	if a == nil {
		return "missing"
	}
	if a.Status != "running" && a.Status != "ready" {
		return "conflict"
	}
	for _, prior := range s.Costs {
		if prior.Key == key && s.Activities[prior.Task].Kind == a.Kind {
			return "duplicate"
		}
	}
	amount, reason := charge(a.Kind, key, s.Projects[a.Project].Company, sources)
	if reason != "" {
		return reason
	}
	if reason = a.Charge(amount); reason != "" {
		return reason
	}
	s.Costs[id] = delivery.Posting{Task: ref, Key: key, Charge: amount}
	return ""
}
