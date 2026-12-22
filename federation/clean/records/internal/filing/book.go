// Package filing coordinates reporting against one independently committed book.
package filing

import "network/group/records/internal/filing/model"

type Book struct {
	Senders map[string]*model.Sender
	Returns map[string]*model.Return
	Items   map[string]*model.Item
}

func NewBook() *Book {
	return &Book{
		Senders: map[string]*model.Sender{},
		Returns: map[string]*model.Return{},
		Items:   map[string]*model.Item{},
	}
}

// The network adapter supplies only observations and independently committed
// operations. The book owns all eligibility and transition decisions.
type Peers interface {
	Unit(id string) (company, status, failure string)
	Evidence(kind, key string) (model.Evidence, string)
	Sign(id, mandate, actor, unit string, count int) string
	Receive(id, sender string, serial, protocol int, payload string) string
	Status(id string) (state, reason, failure string)
}

type Service struct {
	*Book
	Peers Peers
}

func (s Service) Enroll(id, unit, actor string) string {
	if s.Senders[id] != nil {
		return "duplicate"
	}
	company, status, err := s.Peers.Unit(unit)
	if err != "" {
		return err
	}
	if status != "active" {
		return "conflict"
	}
	s.Senders[id] = &model.Sender{Unit: unit, Company: company, Officer: actor, Protocol: 1, Status: "enabled"}
	return ""
}

func (b *Book) Open(id, sender, actor string, period int) string {
	if b.Returns[id] != nil {
		return "duplicate"
	}
	owner := b.Senders[sender]
	if owner == nil {
		return "missing"
	}
	draft, err := owner.Prepare(sender, "", actor, period)
	if err != "" {
		return err
	}
	for _, r := range b.Returns {
		if r.Sender == sender && r.Period == period && r.Parent == "" && r.Status != "void" {
			return "duplicate"
		}
	}
	b.Returns[id] = draft
	return ""
}

func (b *Book) Amend(id, parent, actor string) string {
	if b.Returns[id] != nil {
		return "duplicate"
	}
	prior := b.Returns[parent]
	if prior == nil {
		return "missing"
	}
	// Acceptance supersedes the predecessor atomically. Exactly one
	// accepted return can therefore head a chain.
	if prior.Status != "accepted" {
		return "conflict"
	}
	draft, err := b.Senders[prior.Sender].Prepare(prior.Sender, parent, actor, prior.Period)
	if err != "" {
		return err
	}
	for _, r := range b.Returns {
		if r.Parent == parent && r.Status != "void" {
			return "duplicate"
		}
	}
	b.Returns[id] = draft
	return ""
}

func (b *Book) included(id string) []*model.Item {
	var items []*model.Item
	for _, item := range b.Items {
		if item.Return == id && item.Status == "included" {
			items = append(items, item)
		}
	}
	return items
}

func (s Service) Include(id, ref, kind, key string) string {
	if s.Items[id] != nil {
		return "duplicate"
	}
	r := s.Returns[ref]
	if r == nil {
		return "missing"
	}
	if r.Status != "draft" {
		return "conflict"
	}
	switch kind {
	case "wages", "imports", "clearing", "credit":
	default:
		return "invalid"
	}
	for _, item := range s.included(ref) {
		if item.Kind == kind && item.Key == key {
			return "duplicate"
		}
	}
	evidence, err := s.Peers.Evidence(kind, key)
	if err != "" {
		return err
	}
	item := &model.Item{ID: id, Return: ref, Kind: kind, Key: key}
	if err = item.Verify(evidence, s.Senders[r.Sender].Company, r); err != "" {
		return err
	}
	s.Items[id] = item
	return ""
}

func (b *Book) Remove(id string) string {
	item := b.Items[id]
	if item == nil {
		return "missing"
	}
	if item.Status != "included" || b.Returns[item.Return].Status != "draft" {
		return "conflict"
	}
	item.Status = "removed"
	return ""
}

func (b *Book) Submit(id string) string {
	r := b.Returns[id]
	if r == nil {
		return "missing"
	}
	return r.Submit(b.Senders[r.Sender], b.included(id))
}

func (s Service) Sign(id, mandate, actor string) string {
	r := s.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "submitted" {
		return "conflict"
	}
	sender := s.Senders[r.Sender]
	if actor != sender.Officer {
		return "denied"
	}
	if err := s.Peers.Sign(id, mandate, actor, sender.Unit, r.Count); err != "" {
		return err
	}
	r.Status = "signed"
	return ""
}

func (s Service) Send(id string) string {
	r := s.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "signed" {
		return "conflict"
	}
	if err := s.Peers.Receive(id, r.Sender, r.Serial, r.Protocol, r.Payload); err != "" {
		return err
	}
	r.Status = "pending"
	return ""
}

func (s Service) Poll(id string) string {
	r := s.Returns[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "pending" {
		return "conflict"
	}
	status, reason, err := s.Peers.Status(id)
	if err != "" {
		return err
	}
	return r.Decide(status, reason, s.Returns[r.Parent])
}

func (s Service) Administer(id, action string) string {
	sender := s.Senders[id]
	if sender == nil {
		return "missing"
	}
	switch action {
	case "suspend":
		return sender.Suspend()
	case "restore":
		return sender.Restore()
	case "modernize":
		return sender.Modernize()
	}
	return "unknown"
}
func (s Service) Void(id string) string {
	r := s.Returns[id]
	if r == nil {
		return "missing"
	}
	return r.Void()
}
