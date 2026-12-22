package usecase

import "sort"

func (b *Book) revise(c Command) string {
	sale, found := b.Sales[c.ID]
	if !found {
		return "unknown_order"
	}
	var code string
	switch c.Op {
	case "hold", "release":
		code = sale.SetHold(c.Op == "hold")
	case "schedule":
		code = sale.Schedule(b.Day, c.Day)
	case "amend":
		p := b.project().Products[sale.Item]
		code = sale.Amend(c.Units, p.Stock, p.Price)
		if code == "ok" {
			b.Audit = append(b.Audit, Event{c.ID, "amend", 0})
		}
	}
	if code == "ok" {
		b.Sales[c.ID] = sale
	}
	return code
}

func (b *Book) expire(day int) string {
	if day <= b.Day || day > 365000 {
		return "invalid"
	}
	groups := map[int][]string{}
	for key, sale := range b.Sales {
		if sale.Due > 0 && sale.Due <= day {
			groups[sale.Due] = append(groups[sale.Due], key)
		}
	}
	var days []int
	for d := range groups {
		days = append(days, d)
	}
	sort.Ints(days)
	for _, d := range days {
		sort.Strings(groups[d])
		for _, id := range groups[d] {
			sale := b.Sales[id]
			if sale.Change("cancel", false) != "ok" {
				panic("invalid deadline")
			}
			b.Sales[id] = sale
			b.Audit = append(b.Audit, Event{id, "expire", 0})
		}
	}
	b.Day = day
	return "ok"
}

func (b *Book) communicate(c Command) string {
	if c.Op == "subscribe" {
		if _, found := b.Accounts[c.Customer]; !found {
			return "unknown_customer"
		}
		if c.Active {
			b.Audience[c.Customer] = true
		} else {
			delete(b.Audience, c.Customer)
		}
		return "ok"
	}
	d, ok := b.Outbox[c.ID]
	if !ok {
		return "unknown_notice"
	}
	if c.Op == "retry" {
		ok = d.Retry()
	} else {
		ok = d.Send(c.Failed)
	}
	if !ok {
		return "conflict"
	}
	b.Outbox[c.ID] = d
	return "ok"
}
