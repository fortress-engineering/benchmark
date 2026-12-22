package assurance

import (
	"strings"

	"network/wire"
)

type alert struct {
	Incident, Bulletin, Site string
}

type notice struct {
	Alert, Device, Owner, Sale, Offer, Status string
	Observed, Notified                        int
	Ticket                                    string
	Close                                     int
	Escalated                                 bool
	Grant                                     string
}

func (s *state) publish(c wire.Command, call wire.Call) wire.Result {
	if s.Alerts[c.ID] != nil {
		return result("duplicate")
	}
	i := s.Incidents[c.Ref]
	if i == nil {
		return result("missing")
	}
	if i.Status != "active" {
		return result("conflict")
	}
	b, code := read(call, "service", "bulletin", c.Key, 5)
	if code != "ok" {
		return result(code)
	}
	if b[0] != i.SKU {
		return result("mismatch")
	}
	if b[3] != "active" || number(b[2]) < i.Deadline {
		return result("expired")
	}
	for _, a := range s.Alerts {
		if a.Incident == c.Ref && a.Site == b[1] {
			return result("duplicate")
		}
	}
	s.Alerts[c.ID] = &alert{Incident: c.Ref, Bulletin: c.Key, Site: b[1]}
	return result("ok")
}

func (s *state) propose(c wire.Command, call wire.Call) wire.Result {
	if s.Notices[c.ID] != nil {
		return result("duplicate")
	}
	a := s.Alerts[c.Ref]
	if a == nil {
		return result("missing")
	}
	if s.Incidents[a.Incident].Status != "active" {
		return result("conflict")
	}
	for _, n := range s.Notices {
		if n.Device == c.Key && s.Alerts[n.Alert].Incident == a.Incident {
			return result("duplicate")
		}
	}
	if s.compliance(a.Incident).Free < 1 {
		return result("excess")
	}
	d, code := read(call, "service", "device", c.Key, 9)
	if code != "ok" {
		return result(code)
	}
	sale, ok := strings.CutPrefix(d[0], "S~")
	if !ok || d[5] != "active" {
		return result("excluded")
	}
	s.Notices[c.ID] = &notice{Alert: c.Ref, Device: c.Key, Owner: d[2], Sale: sale, Observed: s.Today, Status: "proposed"}
	return result("ok")
}

func (s *state) outreach(c wire.Command, call wire.Call) wire.Result {
	n := s.Notices[c.ID]
	if n == nil {
		return result("missing")
	}
	a := s.Alerts[n.Alert]
	i := s.Incidents[a.Incident]
	switch c.Op {
	case "noticeview":
		return row(c.ID, n.Alert, n.Device, n.Owner, n.Sale, n.Offer, n.Status, n.Notified, n.Ticket, n.Close)
	case "screen":
		if n.Status != "proposed" {
			return result("conflict")
		}
		sale, code := read(call, "sales", "progress", n.Sale, 7)
		if code != "ok" {
			return result(code)
		}
		if sale[2] != "exported" {
			return result("waiting")
		}
		n.Offer, n.Status = sale[0], "screening"
	case "identify":
		if n.Status != "screening" {
			return result("conflict")
		}
		offer, code := read(call, "sales", "offer", n.Offer, 15)
		if code != "ok" {
			return result(code)
		}
		if offer[1] != i.SKU {
			n.Status = "excluded"
		} else {
			n.Status, n.Notified = "notified", s.Today
		}
	case "acknowledge":
		if n.Status != "notified" {
			return result("conflict")
		}
		if c.Actor != n.Owner {
			return result("forbidden")
		}
		n.Status = "acknowledged"
	case "escalate":
		if n.Status != "notified" && n.Status != "acknowledged" {
			return result("conflict")
		}
		if c.Actor != i.Coordinator {
			return result("forbidden")
		}
		if s.Today <= i.Deadline {
			return result("early")
		}
		if n.Escalated {
			return result("duplicate")
		}
		n.Escalated = true
	case "verify":
		return s.verify(n, a, c.Ref, call)
	}
	return result("ok")
}

func (s *state) verify(n *notice, a *alert, ticket string, call wire.Call) wire.Result {
	if n.Status != "acknowledged" {
		return result("conflict")
	}
	for _, other := range s.Notices {
		if other.Ticket == ticket && s.Alerts[other.Alert].Incident == a.Incident {
			return result("duplicate")
		}
	}
	repair, code := read(call, "service", "case", ticket, 10)
	if code != "ok" {
		return result(code)
	}
	if repair[0] != n.Device || repair[1] != n.Owner || repair[4] != a.Bulletin || repair[2] != a.Site {
		return result("mismatch")
	}
	if repair[6] != "closed" {
		return result("waiting")
	}
	n.Status, n.Ticket, n.Close = "remedied", ticket, number(repair[9])
	return result("ok")
}
