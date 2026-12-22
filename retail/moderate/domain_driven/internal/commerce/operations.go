package commerce

import "sort"

func (d *Desk) revise(c Command) string {
	o := d.sales[c.ID]
	if o == nil {
		return "unknown_order"
	}
	switch c.Op {
	case "hold", "release":
		return o.SetHold(c.Op == "hold")
	case "schedule":
		return o.Schedule(d.day, c.Day)
	default:
		item := d.stock[o.Item()]
		code := o.Amend(c.Units, item.Price(), item.Adjust)
		if code == "ok" {
			d.journal = append(d.journal, Event{c.ID, "amend", 0})
		}
		return code
	}
}

func (d *Desk) advance(day int) string {
	if day <= d.day || day > 365000 {
		return "invalid"
	}
	var expired []string
	for id, sale := range d.sales {
		if sale.Due() != 0 && sale.Due() <= day {
			expired = append(expired, id)
		}
	}
	sort.Slice(expired, func(i, j int) bool {
		a, b := expired[i], expired[j]
		x, y := d.sales[a].Due(), d.sales[b].Due()
		if x == y {
			return a < b
		}
		return x < y
	})
	for _, id := range expired {
		o := d.sales[id]
		event, code := o.Apply("cancel", false)
		if code != "ok" {
			panic("ineligible expiry")
		}
		d.stock[o.Item()].Release(event.Released)
		d.journal = append(d.journal, Event{id, "expire", 0})
	}
	d.day = day
	return "ok"
}
