// Package filing owns the return register and the rules for its exchange.
package filing

// A port returns an empty code on success, otherwise a business or delivery failure.
type Charter interface {
	Unit(id string) (company, status, failure string)
	SignReport(id, mandate, officer, unit string, count int) string
}

type Sender struct {
	Unit, Company, Officer, Status string
	Protocol, LastSerial           int
}

type Return struct {
	Sender, Preparer, Parent, Status, Reason string
	Period, Protocol, Serial, Count          int
	Payload                                  string
}

type Book struct {
	Senders map[string]*Sender
	Returns map[string]*Return
	Items   map[string]*Item
}

func New() Book {
	return Book{map[string]*Sender{}, map[string]*Return{}, map[string]*Item{}}
}

func (b Book) Enroll(id, unit, officer string, charter Charter) string {
	if b.Senders[id] != nil {
		return "duplicate"
	}
	company, status, failure := charter.Unit(unit)
	if failure != "" {
		return failure
	}
	if status != "active" {
		return "conflict"
	}
	b.Senders[id] = &Sender{Unit: unit, Company: company, Officer: officer, Status: "enabled", Protocol: 1}
	return ""
}

func (b Book) Suspend(id string) string {
	s := b.Senders[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "enabled" {
		return "conflict"
	}
	s.Status = "suspended"
	return ""
}

func (b Book) Restore(id string) string {
	s := b.Senders[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "suspended" {
		return "conflict"
	}
	s.Status = "enabled"
	return ""
}

func (b Book) Modernize(id string) string {
	s := b.Senders[id]
	if s == nil {
		return "missing"
	}
	if s.Protocol != 1 {
		return "conflict"
	}
	s.Protocol = 2
	return ""
}

func (b Book) Open(id, sender, preparer string, period int) string {
	if b.Returns[id] != nil {
		return "duplicate"
	}
	s := b.Senders[sender]
	if s == nil {
		return "missing"
	}
	if s.Status != "enabled" {
		return "conflict"
	}
	if period < 1 || period > 365000 {
		return "invalid"
	}
	if s.Officer == preparer {
		return "separation"
	}
	for _, r := range b.Returns {
		if r.Sender == sender && r.Period == period && r.Parent == "" && r.Status != "void" {
			return "duplicate"
		}
	}
	b.Returns[id] = &Return{Sender: sender, Period: period, Preparer: preparer, Protocol: s.Protocol, Status: "draft"}
	return ""
}

func (b Book) Amend(id, parent, preparer string) string {
	if b.Returns[id] != nil {
		return "duplicate"
	}
	p := b.Returns[parent]
	if p == nil {
		return "missing"
	}
	if p.Status != "accepted" {
		return "conflict"
	}
	s := b.Senders[p.Sender]
	if s.Status != "enabled" {
		return "conflict"
	}
	if s.Officer == preparer {
		return "separation"
	}
	// Acceptance supersedes the immediate parent, so only the latest
	// accepted version can reach this check.
	for _, r := range b.Returns {
		if r.Parent == parent && r.Status != "void" {
			return "duplicate"
		}
	}
	b.Returns[id] = &Return{Sender: p.Sender, Period: p.Period, Parent: parent, Preparer: preparer, Protocol: s.Protocol, Status: "draft"}
	return ""
}

func (b Book) Void(id string) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "draft" && r.Status != "rejected" {
		return "conflict"
	}
	r.Status = "void"
	return ""
}

func (b Book) Effective(sender string, period int) (string, *Return) {
	for id, r := range b.Returns {
		if r.Sender == sender && r.Period == period && r.Status == "accepted" {
			return id, r
		}
	}
	return "", nil
}

func (b Book) Chain(id string) map[string]*Return {
	root := b.Returns[id]
	if root == nil {
		return nil
	}
	chain := map[string]*Return{}
	for key, r := range b.Returns {
		if r.Sender == root.Sender && r.Period == root.Period && r.Status != "void" {
			chain[key] = r
		}
	}
	return chain
}
