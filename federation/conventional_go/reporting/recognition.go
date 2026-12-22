package reporting

import (
	"encoding/json"
	"strconv"

	"network/wire"
)

type ledger struct {
	Schema, Today, Closed int
	OpenCut               string
	Books                 map[string]*book
	Agreements            map[string]*agreement
	Lines                 map[string]*line
	Cuts                  map[string]*cut
	Movements             map[string]*movement
	Offers                map[string]*proposal
}

type book struct{ Unit, Company, Controller, Status string }

type agreement struct {
	Book, Kind, Key, Maker, Status string
	Price                          int      `json:",omitempty"`
	Pricing                        *pricing `json:",omitempty"`
}

type pricing struct{ Original, Current, Revision int }

func (a *agreement) prices() pricing {
	if a.Pricing != nil {
		return *a.Pricing
	}
	return pricing{Original: a.Price, Current: a.Price, Revision: 1}
}

func (a *agreement) migrate() {
	p := a.prices()
	a.Pricing = &p
	a.Price = 0
}

// Recognition records performance against consideration captured at acquisition.
func Recognition(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var l ledger
	if previous == nil {
		l.Schema, l.Today = 1, 1
		l.Books = make(map[string]*book)
		l.Agreements = make(map[string]*agreement)
		l.Lines = make(map[string]*line)
		l.Cuts = make(map[string]*cut)
		l.Movements = make(map[string]*movement)
		l.Offers = make(map[string]*proposal)
	} else {
		if err := json.Unmarshal(previous, &l); err != nil {
			panic(err)
		}
		l.validate()
	}
	return finish(previous, &l, l.execute(c, call))
}

func (l *ledger) validate() {
	if (l.Schema != 1 && l.Schema != 2) || !date(l.Today) || l.Closed < 0 || l.Closed > l.Today ||
		l.Books == nil || l.Agreements == nil || l.Lines == nil || l.Cuts == nil || l.Movements == nil || l.Offers == nil {
		panic("invalid recognition snapshot")
	}
	for _, a := range l.Agreements {
		if l.Schema == 1 {
			if a.Pricing != nil || !positive(a.Price) {
				panic("invalid legacy price")
			}
		} else if a.Price != 0 || a.Pricing == nil || !positive(a.Pricing.Original) || !positive(a.Pricing.Current) || a.Pricing.Revision < 1 {
			panic("invalid revision history")
		}
	}
}

func (l *ledger) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "calendar":
		return row("schema", l.Schema, l.Today, l.Closed, l.OpenCut)
	case "advance":
		if c.Day <= l.Today {
			return result("stale")
		}
		if !date(c.Day) {
			return result("invalid")
		}
		l.Today = c.Day
	case "migrate":
		if l.Schema != 1 {
			return result("conflict")
		}
		for _, a := range l.Agreements {
			a.migrate()
		}
		l.Schema = 2
	case "book":
		if l.Books[c.ID] != nil {
			return result("duplicate")
		}
		unit, reply := lookup(call, "charter", "unit", c.Ref)
		if reply.Code != "ok" {
			return reply
		}
		if len(unit) != 4 || unit[3] != "active" {
			return result("conflict")
		}
		l.Books[c.ID] = &book{Unit: c.Ref, Company: unit[0], Controller: c.Actor, Status: "open"}
	case "lock", "unlock", "owner":
		b := l.Books[c.ID]
		if b == nil {
			return result("missing")
		}
		if c.Op == "owner" {
			return row(c.ID, b.Unit, b.Company, b.Controller, b.Status)
		}
		if c.Op == "lock" {
			if b.Status != "open" {
				return result("conflict")
			}
			b.Status = "locked"
		} else {
			if b.Status != "locked" {
				return result("conflict")
			}
			b.Status = "open"
		}
	case "acquire":
		return l.acquire(c, call)
	case "origin", "cancel", "submit", "authorize", "return", "position":
		return l.contract(c, call)
	case "split":
		return l.split(c)
	case "line", "deliver", "remove":
		return l.performance(c)
	case "cut", "calculate", "seal", "abandon", "period", "movement":
		return l.period(c)
	case "propose", "reject", "apply", "offer", "revision", "roll":
		if l.Schema != 2 {
			return result("upgrade")
		}
		return l.credit(c)
	default:
		return result("unknown")
	}
	return result("ok")
}

func (l *ledger) acquire(c wire.Command, call wire.Call) wire.Result {
	if l.Agreements[c.ID] != nil {
		return result("duplicate")
	}
	b := l.Books[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Status != "open" {
		return result("conflict")
	}

	var service, op string
	var index int
	switch c.Kind {
	case "trade":
		service, op, index = "sales", "receivable", 3
	case "term":
		service, op, index = "subscription", "invoice", 5
	case "transfer":
		service, op, index = "treasury", "wire", 1
	default:
		return result("invalid")
	}
	for _, a := range l.Agreements {
		if a.Kind == c.Kind && a.Key == c.Key && a.Status != "void" {
			return result("duplicate")
		}
	}
	if c.Actor == b.Controller {
		return result("separation")
	}

	source, reply := lookup(call, service, op, c.Key)
	if reply.Code != "ok" {
		return reply
	}
	if c.Kind == "transfer" && (len(source) != 8 || source[7] != "final") {
		return result("waiting")
	}
	if len(source) <= index {
		return result("invalid")
	}
	price, err := strconv.Atoi(source[index])
	if err != nil || !positive(price) {
		return result("invalid")
	}
	a := &agreement{Book: c.Ref, Kind: c.Kind, Key: c.Key, Maker: c.Actor, Status: "draft", Price: price}
	if l.Schema == 2 {
		a.migrate()
	}
	l.Agreements[c.ID] = a
	return result("ok")
}
