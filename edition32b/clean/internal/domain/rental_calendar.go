package domain

const LastRentalDay = 365000

type RentalRate struct {
	Class                   string
	Daily, Included, Excess int
}

func (r RentalRate) Valid() bool {
	return r.Daily >= 1 && r.Daily <= 100000 && r.Included >= 0 && r.Included <= 10000 && r.Excess >= 1 && r.Excess <= 10000
}

type RentalPeriod struct{ Start, End int }

func (p RentalPeriod) Days() int { return p.End - p.Start + 1 }
func (p RentalPeriod) Valid(today int) bool {
	return p.Start >= today && p.Days() >= 1 && p.Days() <= 365 && p.End <= LastRentalDay
}

type Booking struct {
	Asset, Tariff, Renter, Status string
	RentalPeriod
	Security, Picked, Returned, StartMeter int
	Invoice                                *RentalInvoice
}

type RentalCalendar map[string]*Booking

func (b Booking) Active() bool { return b.Status == "reserved" || b.Status == "out" }

// Index occupied serials once for a search across all sites and assets.
func (cal RentalCalendar) Busy(p RentalPeriod, except string) map[string]bool {
	busy := make(map[string]bool)
	for id, b := range cal {
		if id != except && b.Active() && b.Start <= p.End && p.Start <= b.End {
			busy[b.Asset] = true
		}
	}
	return busy
}

type RentalOption struct {
	Asset                            string
	Meter, Commission, End, Security int
}

func (o RentalOption) Prefer(id string, a Asset) bool {
	if o.Asset == "" || a.Meter != o.Meter {
		return o.Asset == "" || a.Meter < o.Meter
	}
	if a.Commission != o.Commission {
		return a.Commission < o.Commission
	}
	return id < o.Asset
}

// A new reservation starts with zero security. Extensions replace the
// existing hold in place once all eligibility checks have succeeded.
func (cal RentalCalendar) Secure(id string, b *Booking, p RentalPeriod, a Asset, class AssetClass, rate RentalRate, w *Renter) Fault {
	if !a.InspectedThrough(class, p.End) {
		return "inspection"
	}
	if cal.Busy(p, id)[b.Asset] {
		return "busy"
	}
	security := p.Days() * rate.Daily
	if f := w.Hold(p.End, security-b.Security); f != "" {
		return f
	}
	b.RentalPeriod, b.Security = p, security
	cal[id] = b
	return ""
}

func (b *Booking) Cancel(actor string, w *Renter) Fault {
	if b.Status != "reserved" {
		return Conflict
	}
	if actor != b.Renter {
		return Forbidden
	}
	w.Held -= b.Security
	b.Status = "cancelled"
	return ""
}
