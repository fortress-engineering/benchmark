package domain

const maxRepairAmount = 30_000_000_000

type RepairPayment struct {
	Ticket, Actor string
	Amount        int
}

func (t *Ticket) Collect(p RepairPayment, shift *Shift) Fault {
	if t.Status != "repaired" {
		return Conflict
	}
	if p.Actor == t.Owner || p.Actor == shift.Technician {
		return Forbidden
	}
	if p.Amount < 1 || p.Amount > maxRepairAmount || p.Amount > t.Agreed.Due()-t.Paid {
		return Invalid
	}
	t.Paid += p.Amount
	return ""
}

func (t Ticket) CanRelease() Fault {
	if t.Status != "repaired" {
		return Conflict
	}
	if t.Paid != t.Agreed.Due() {
		return "balance"
	}
	return ""
}

type RepairInvoice struct {
	Estimate
	Paid, Balance, Approved, WriteOff int
}

func (t Ticket) Invoice(claim *RepairClaim) *RepairInvoice {
	if t.Agreed == nil {
		return nil
	}
	v := &RepairInvoice{Estimate: *t.Agreed, Paid: t.Paid, Balance: t.Agreed.Due() - t.Paid}
	if claim != nil && claim.Status == "settled" {
		v.Approved = claim.Approved
		v.WriteOff = v.Benefit - v.Approved
	}
	return v
}

type ServiceReport struct {
	Day, Count, Charges, Benefit, Paid, Outstanding int
	Unsettled, Recovered, WrittenOff                int
}

func (r *ServiceReport) Include(v RepairInvoice) {
	r.Count++
	r.Charges += v.Total
	r.Benefit += v.Benefit
	r.Paid += v.Paid
	r.Outstanding += v.Balance
	r.Unsettled += v.Benefit - v.Approved - v.WriteOff
	r.Recovered += v.Approved
	r.WrittenOff += v.WriteOff
}
