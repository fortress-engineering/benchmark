// Package filing is the reporting context. The register enforces global
// namespaces, then delegates decisions to the owning sender and return.
package filing

import (
	"fmt"
	"network/wire"
)

type Register struct{ Senders map[string]*sender }

func NewRegister() *Register { return &Register{Senders: make(map[string]*sender)} }

func (reg *Register) find(id string) (string, *sender, *taxReturn) {
	for key, s := range reg.Senders {
		if r := s.Returns[id]; r != nil {
			return key, s, r
		}
	}
	return "", nil, nil
}

func (reg *Register) item(id string) (string, *taxReturn, *item) {
	for _, s := range reg.Senders {
		for key, r := range s.Returns {
			if i := r.Items[id]; i != nil {
				return key, r, i
			}
		}
	}
	return "", nil, nil
}

func result(code string) wire.Result {
	if code == "" {
		code = "ok"
	}
	return wire.Result{Code: code}
}

func row(id, value string) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: value}}
}

func (reg *Register) Execute(c wire.Command, call wire.Call) wire.Result {
	peers := exchange{call}
	switch c.Op {
	case "enroll":
		if reg.Senders[c.ID] != nil {
			return result("duplicate")
		}
		company, err := peers.company(c.Ref)
		if err != "" {
			return result(err)
		}
		reg.Senders[c.ID] = &sender{Unit: c.Ref, Company: company, Officer: c.Actor, Status: "enabled",
			Protocol: 1, Returns: make(map[string]*taxReturn)}
		return result("")
	case "sender", "suspend", "restore", "modernize", "effective":
		s := reg.Senders[c.ID]
		if s == nil {
			return result("missing")
		}
		switch c.Op {
		case "suspend":
			return result(s.suspend())
		case "restore":
			return result(s.restore())
		case "modernize":
			return result(s.modernize())
		case "effective":
			return s.effective(c.ID, c.Day)
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%s:%d:%d", s.Unit, s.Company, s.Officer, s.Status, s.Protocol, s.LastSerial))
	case "open", "amend":
		if _, _, r := reg.find(c.ID); r != nil {
			return result("duplicate")
		}
		if c.Op == "open" {
			s := reg.Senders[c.Ref]
			if s == nil {
				return result("missing")
			}
			return result(s.prepare(c.ID, "", c.Actor, c.Day))
		}
		_, s, _ := reg.find(c.Ref)
		if s == nil {
			return result("missing")
		}
		return result(s.prepare(c.ID, c.Ref, c.Actor, 0))
	case "include":
		if _, _, i := reg.item(c.ID); i != nil {
			return result("duplicate")
		}
		_, s, r := reg.find(c.Ref)
		if r == nil {
			return result("missing")
		}
		return result(r.include(c.ID, c.Kind, c.Key, s.Company, func() (observation, string) {
			return peers.observe(c.Kind, c.Key)
		}))
	case "remove", "item":
		id, r, i := reg.item(c.ID)
		if i == nil {
			return result("missing")
		}
		if c.Op == "remove" {
			return result(r.remove(c.ID))
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%d:%s", id, i.Kind, i.Key, i.A, i.B, i.Status))
	case "void", "submit", "sign", "send", "poll", "filing", "totals", "payload", "chain", "delta":
		key, s, r := reg.find(c.ID)
		if r == nil {
			return result("missing")
		}
		switch c.Op {
		case "void":
			return result(r.void())
		case "submit":
			return result(s.submit(key, c.ID))
		case "sign":
			return result(r.sign(c.Actor, s.Officer, func(count int) string {
				return peers.authorize(c.ID, c.Ref, c.Actor, s.Unit, count)
			}))
		case "send":
			return result(r.send(func(serial, protocol int, payload string) string {
				return peers.deliver(c.ID, key, serial, protocol, payload)
			}))
		case "poll":
			return result(s.poll(c.ID, func() (decision, string) { return peers.status(c.ID) }))
		}
		return s.project(key, r, c)
	}
	return result("unknown")
}
