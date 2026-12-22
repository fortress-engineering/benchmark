package depot

import "network/application"

type Payment struct {
	Ticket, Actor string
	Amount        int
}

func (d *Depot) Payment(id, ticket string, amount int, actor string) application.Status {
	if _, ok := d.Payments[id]; ok {
		return application.Duplicate
	}
	t := d.Tickets[ticket]
	if s := t.require("repaired"); s != application.OK {
		return s
	}
	if actor == t.Owner || actor == d.Shifts[t.Visit].Technician {
		return application.Forbidden
	}
	if amount <= 0 || amount > t.Balance() {
		return application.Invalid
	}
	d.Payments[id] = Payment{Ticket: ticket, Actor: actor, Amount: amount}
	t.Paid += amount
	return application.OK
}

func (t *Ticket) Balance() int { return t.Agreed.Due() - t.Paid }

func (d *Depot) Release(id string, carrier Courier) application.Status {
	t := d.Tickets[id]
	if t == nil {
		return application.Missing
	}
	switch t.Status {
	case "outbound", "closed":
		return application.OK
	case "repaired":
		if t.Balance() != 0 {
			return "balance"
		}
		if s := carrier.Book(id, t.Device, t.Site); s != application.OK {
			return s
		}
		t.Status = "outbound"
		return application.OK
	default:
		return application.Conflict
	}
}

func (d *Depot) Close(id string, carrier Courier) application.Status {
	t := d.Tickets[id]
	if t == nil {
		return application.Missing
	}
	if t.Status == "closed" {
		return application.OK
	}
	if t.Status != "outbound" {
		return application.Conflict
	}
	if s := carrier.Track(id); s != application.OK {
		return s
	}
	t.Status, t.ClosedDay = "closed", d.Today
	d.Devices[t.Device].OpenTicket = ""
	return application.OK
}
