package domain

// A zero Fault means an accepted operation.
type Fault string

const (
	Invalid   Fault = "invalid"
	Conflict  Fault = "conflict"
	Shortage  Fault = "shortage"
	Forbidden Fault = "forbidden"
	Waiting   Fault = "waiting"
	Disputed  Fault = "disputed"
)

type Order struct {
	SKU                           string
	Units, Amount, Tax, Allocated int
}

func (o Order) Valid() bool {
	return o.Units >= 1 && o.Units <= 10000 && o.Amount >= 1 && o.Amount <= 10_000_000_000 && o.Tax >= 0 && o.Tax <= o.Amount
}

type Request struct {
	Order, Site, Requester string
	Units                  int
}

type Return struct {
	Request
	Gross, Tax                               int
	Status, Disposition, Inspector, Approver string
}

func (o *Order) Allocate(req Request) (*Return, Fault) {
	if req.Units <= 0 {
		return nil, Invalid
	}
	end := o.Allocated + req.Units
	if end > o.Units {
		return nil, Shortage
	}
	// Successive differences conserve each component through the final unit.
	share := func(total int) int {
		return total*end/o.Units - total*o.Allocated/o.Units
	}
	tax := share(o.Tax)
	gross := tax + share(o.Amount-o.Tax)
	if gross == 0 {
		return nil, "dust"
	}
	o.Allocated = end
	return &Return{Request: req, Gross: gross, Tax: tax, Status: "authorized"}, ""
}

type Intake struct {
	Order, Site, SKU string
	Units            int
}
type Receipt struct {
	Intake
	Status, Inspector string
}

func (r Return) Expected(sku string) Intake {
	return Intake{r.Order, r.Site, sku, r.Units}
}
func (r Return) CanConfirm(actor string) Fault {
	if r.Status != "docked" {
		return Conflict
	}
	if actor == r.Requester {
		return Forbidden
	}
	return ""
}
func (r *Return) Confirm(actor, sku string, receipt Receipt) Fault {
	if f := r.CanConfirm(actor); f != "" {
		return f
	}
	if receipt.Status == "pending" {
		return Waiting
	}
	if receipt.Intake != r.Expected(sku) {
		return Disputed
	}
	if actor == receipt.Inspector {
		return Forbidden
	}
	if receipt.Status != "release" && receipt.Status != "scrap" {
		return Disputed
	}
	r.Status, r.Disposition = "approved", receipt.Status
	r.Inspector, r.Approver = receipt.Inspector, actor
	return ""
}

type Shipment struct{ ReturnID, Actor, Status string }
