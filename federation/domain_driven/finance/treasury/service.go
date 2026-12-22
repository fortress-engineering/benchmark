package treasury

import (
	"encoding/json"
	"fmt"
	"network/wire"
)

func restore(previous []byte) *book {
	if previous == nil {
		return &book{Today: 1, Pockets: map[string]*pocket{}, Deposits: map[string]deposit{},
			Corridors: map[string]*corridor{}, Transfers: map[string]*transfer{}}
	}
	var b book
	if err := json.Unmarshal(previous, &b); err != nil {
		panic(err)
	}
	if b.Today < 1 || b.Today > 365000 || b.Pockets == nil || b.Deposits == nil ||
		b.Corridors == nil || b.Transfers == nil {
		panic("invalid treasury book")
	}
	return &b
}

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	b := restore(previous)
	p := peers{call}
	switch c.Op {
	case "position", "route", "balance", "wire", "reconcile":
		return previous, b.lookup(c, p)
	}
	result := wire.Result{Code: b.execute(c, p)}
	if result.Code != "ok" {
		return previous, result
	}
	next, err := json.Marshal(b)
	if err != nil {
		panic(err)
	}
	return next, result
}

func (b *book) execute(c wire.Command, p peers) string {
	switch c.Op {
	case "pocket":
		return b.open(c.ID, c.Ref, c.Kind, p)
	case "deposit":
		return b.deposit(c.ID, c.Ref, c.Amount)
	case "suspend":
		return b.Pockets[c.ID].transition("open", "suspended")
	case "reopen":
		return b.Pockets[c.ID].transition("suspended", "open")
	case "corridor":
		return b.establish(c.ID, c.Ref, c.Key, c.Amount, c.Tax)
	case "amend":
		return b.Corridors[c.ID].amend(c.Amount, c.Tax)
	case "stop":
		return b.Corridors[c.ID].transition("active", "stopped")
	case "start":
		return b.Corridors[c.ID].transition("stopped", "active")
	case "advance":
		return b.advance(c.Day)
	case "draft":
		return b.draft(c.ID, c.Ref, c.Amount, c.Day, c.Actor)
	case "reserve", "approve", "cancel", "submit", "transmit", "locate", "settle", "accept", "dispute", "uphold", "recall", "compensate":
		m, ok := b.movement(c.ID)
		if !ok {
			return "missing"
		}
		return m.execute(c, b.Today, p)
	}
	return "unknown"
}

func (m movement) execute(c wire.Command, today int, p peers) string {
	switch c.Op {
	case "reserve":
		return m.reserve(today, c.Key, c.Actor)
	case "approve":
		return m.approve(p)
	case "cancel":
		return m.cancel()
	case "submit":
		return m.transition(ready, pending)
	case "transmit":
		return m.clear(p.commit)
	case "locate":
		return m.clear(p.find)
	case "settle":
		return m.settle()
	case "accept":
		return m.accept(p, c.Key, c.Actor)
	case "dispute":
		return m.dispute(c.Actor)
	case "uphold":
		return m.transition(contested, posted)
	case "recall":
		return m.transition(contested, recalling)
	case "compensate":
		return m.compensate(p)
	}
	return "unknown"
}

func row(id, format string, fields ...any) wire.Result {
	return wire.Result{Code: "ok", Rows: map[string]string{id: fmt.Sprintf(format, fields...)}}
}

func identifier(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func (b *book) lookup(c wire.Command, house clearingHouse) wire.Result {
	id := c.ID
	switch c.Op {
	case "balance":
		totals := map[string]position{}
		for _, p := range b.Pockets {
			sum := totals[p.Company]
			sum.Cash += p.Cash
			sum.Reserved += p.Reserved
			sum.Incoming += p.Incoming
			sum.Blocked += p.Blocked
			totals[p.Company] = sum
		}
		rows := map[string]string{}
		for company, sum := range totals {
			rows[company] = fmt.Sprintf("%d:%d:%d:%d", sum.Cash, sum.Reserved, sum.Incoming, sum.Blocked)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "position":
		if p := b.Pockets[id]; p != nil {
			return row(id, "%s:%s:%s:%s:%d:%d:%d:%d:%d", p.Unit, p.Company, p.Channel, p.Status,
				p.Cash, p.Reserved, p.Incoming, p.Blocked, p.available())
		}
	case "route":
		if r := b.Corridors[id]; r != nil {
			return row(id, "%s:%s:%d:%d:%s:%d:%d", r.Source, r.Target, r.Limit, r.Rate, r.Status, r.Exposure, r.Tolls)
		}
	case "wire":
		if t := b.Transfers[id]; t != nil {
			return row(id, "%s:%d:%d:%d:%s:%s:%s:%s", t.Facility, t.Principal, t.Toll, t.Expiry, t.Maker,
				identifier(t.Mandate), identifier(t.Approver), t.Status)
		}
	case "reconcile":
		if m, ok := b.movement(id); ok {
			status, code := m.reconcile(house)
			if code != "ok" {
				return wire.Result{Code: code}
			}
			return row(id, "%s", status)
		}
	}
	return wire.Result{Code: "missing"}
}
