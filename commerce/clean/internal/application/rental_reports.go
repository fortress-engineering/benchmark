package application

import "network/internal/domain"

type RentalSchedule map[string]domain.Booking
type RentalDebt struct{ Owed, Days int }
type RentalLiens map[string]RentalDebt

func (r *Rental) report(c Command) Result {
	id := c.ID
	switch c.Op {
	case "asset":
		return read(id, r.Assets[id])
	case "capital":
		return read(id, r.Snapshots[id])
	case "wallet":
		return read(id, r.Renters[id])
	case "booking":
		return read(id, r.Bookings[id])
	case "maintenance":
		return read(id, r.Jobs[id])
	case "invoice":
		b := r.Bookings[id]
		if b == nil {
			return outcome(missing)
		}
		if b.Invoice == nil {
			return outcome(domain.Conflict)
		}
		return read(id, b.Invoice)
	case "calendar":
		if r.Assets[id] == nil {
			return outcome(missing)
		}
		schedule := make(RentalSchedule)
		for key, b := range r.Bookings {
			if b.Asset == id && b.Active() {
				schedule[key] = *b
			}
		}
		return read(id, &schedule)
	case "lien":
		if r.Renters[id] == nil {
			return outcome(missing)
		}
		debts := make(RentalLiens)
		for key, b := range r.Bookings {
			if b.Renter == id && b.Invoice != nil && b.Invoice.Owed() > 0 {
				debts[key] = RentalDebt{b.Invoice.Owed(), r.Today - b.Returned}
			}
		}
		return read(id, &debts)
	case "value", "performance":
		a := r.Assets[id]
		if a == nil {
			return outcome(missing)
		}
		if a.Commission == 0 {
			return outcome(domain.Conflict)
		}
		class := r.Classes[a.Class]
		if c.Op == "value" {
			if c.Day < a.Commission || c.Day > r.Today {
				return outcome(domain.Invalid)
			}
			return Result{Key: id, View: a.Value(*class, c.Day)}
		}
		performance := domain.AssetPerformance{Depreciation: a.Value(*class, r.Today).Accumulated}
		for _, b := range r.Bookings {
			if b.Asset == id && b.Invoice != nil {
				performance.Include(*b.Invoice)
			}
		}
		for _, job := range r.Jobs {
			if job.Asset == id {
				performance.ServiceCost += job.Cost()
			}
		}
		return read(id, &performance)
	}
	return outcome(unknown)
}
