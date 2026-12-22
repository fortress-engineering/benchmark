// Package reconciliation treats each statement, its proof and its
// investigations as a single consistency boundary. Only this context
// decides which independently posted cash uses count toward settlement.
package reconciliation

type settlement struct {
	Facility, Maker string
	Principal       int64
}

type statement struct {
	Period             int
	Settlement         settlement
	Reconciler, Status string
	Evidence           map[string]*proof
	Cases              map[string]*investigation
}

type posting struct {
	Wire   string
	Amount int64
}

type proof struct {
	Kind, Key        string
	Amount           int64
	Status, Reviewer string
}

type allocation struct {
	Count   int
	Applied int64
}

func (s *statement) accepted() allocation {
	var a allocation
	for _, p := range s.Evidence {
		if p.Status == "accepted" {
			a.Count++
			a.Applied += p.Amount
		}
	}
	return a
}

func (s *statement) assessment() string {
	a := s.accepted()
	if a.Count == 0 {
		return "unmatched"
	}
	if a.Count == 1 && a.Applied == s.Settlement.Principal {
		return "matched"
	}
	return "flagged"
}

func (s *statement) admit(actor, kind string) string {
	if s.Status == "verified" {
		return "conflict"
	}
	if actor != s.Reconciler {
		return "denied"
	}
	switch kind {
	case "payroll", "duty", "advance", "recourse":
		return ""
	default:
		return "invalid"
	}
}

func (s *statement) attach(id, kind, key string, amount int64) {
	s.Evidence[id] = &proof{Kind: kind, Key: key, Amount: amount, Status: "accepted"}
	if s.Status != "investigating" {
		s.Status = s.assessment()
	}
}

func (s *statement) independent(actor string) bool {
	return actor != s.Settlement.Maker && actor != s.Reconciler
}

func (s *statement) verify(actor string) string {
	if s.Status != "matched" {
		return "conflict"
	}
	if !s.independent(actor) {
		return "separation"
	}
	for _, i := range s.Cases {
		if i.Investigator == actor || i.Predecessor == actor {
			return "separation"
		}
	}
	for _, p := range s.Evidence {
		if p.Status == "rejected" {
			return "remedy"
		}
	}
	s.Status = "verified"
	return ""
}

type investigation struct {
	Investigator string
	Predecessor  string
	Deadline     int
	Status       string
}

func (s *statement) open(id, actor string, today, days int) string {
	if s.Status != "flagged" && s.Status != "unmatched" {
		return "conflict"
	}
	if !s.independent(actor) {
		return "separation"
	}
	if days < 1 || days > 30 {
		return "invalid"
	}
	s.Cases[id] = &investigation{Investigator: actor, Deadline: today + days, Status: "open"}
	s.Status = "investigating"
	return ""
}

func (s *statement) escalate(i *investigation, actor string, today int) string {
	if i.Status != "open" {
		return "conflict"
	}
	if today <= i.Deadline {
		return "early"
	}
	if !s.independent(actor) || actor == i.Investigator {
		return "separation"
	}
	// A case can escalate once. The original assignment still bars approval.
	i.Predecessor, i.Investigator = i.Investigator, actor
	i.Status = "escalated"
	return ""
}

func (i *investigation) active() bool {
	return i.Status == "open" || i.Status == "escalated"
}

func (i *investigation) assigned(actor string) string {
	if !i.active() {
		return "conflict"
	}
	if i.Investigator != actor {
		return "denied"
	}
	return ""
}

func (s *statement) resolve(i *investigation, actor string) string {
	if code := i.assigned(actor); code != "" {
		return code
	}
	if s.assessment() != "matched" {
		return "variance"
	}
	s.Status = "matched"
	i.Status = "resolved"
	return ""
}

func (s *statement) reject(i *investigation, actor string, p *proof, id string) string {
	if code := i.assigned(actor); code != "" {
		return code
	}
	if p == nil {
		return "missing"
	}
	if p.Status != "accepted" {
		return "conflict"
	}
	if s.Evidence[id] != p {
		return "mismatch"
	}
	p.Status = "rejected"
	p.Reviewer = actor
	return ""
}
