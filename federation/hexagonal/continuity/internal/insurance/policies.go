// Package insurance owns underwriting, reservations and claim settlement.
package insurance

type UnitDirectory interface {
	ActiveUnit(id string) (bool, string)
}

type Signature struct {
	Request, Mandate, Unit, Actor, Role string
	Amount                              int64
}

type Signer interface {
	Sign(Signature) string
}

type Book struct {
	Today    int64
	Policies map[string]*Policy
	Claims   map[string]*Claim
}

type Policy struct {
	Unit, Underwriter, Status            string
	Limit, Share, Deductible, Start, End int64
}

func New() *Book {
	return &Book{Today: 1, Policies: make(map[string]*Policy), Claims: make(map[string]*Claim)}
}

func (b *Book) Advance(day int64) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	b.Today = day
	return ""
}

func (b *Book) Quote(id, unit, actor string, limit, share, deductible int64, units UnitDirectory) string {
	if b.Policies[id] != nil {
		return "duplicate"
	}
	if limit < 1 || limit > 1_000_000 || share < 1 || share > 10000 || deductible < 0 || deductible >= limit {
		return "invalid"
	}
	active, code := units.ActiveUnit(unit)
	if code != "" {
		return code
	}
	if !active {
		return "conflict"
	}
	b.Policies[id] = &Policy{Unit: unit, Underwriter: actor, Status: "quoted", Limit: limit, Share: share, Deductible: deductible}
	return ""
}

func (b *Book) Bind(id, actor, mandate string, end int64, signer Signer) string {
	p := b.Policies[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "quoted" {
		return "conflict"
	}
	if actor == p.Underwriter {
		return "separation"
	}
	if end < b.Today || end > 365000 {
		return "invalid"
	}
	if code := signer.Sign(Signature{id, mandate, p.Unit, actor, "procure", p.Limit}); code != "" {
		return code
	}
	p.Status, p.Start, p.End = "bound", b.Today, end
	return ""
}

func (b *Book) Lapse(id string) string {
	p := b.Policies[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "bound" {
		return "conflict"
	}
	if b.Today <= p.End {
		return "early"
	}
	p.Status = "expired"
	return ""
}

type Exposure struct {
	Reserved, Paid, Available int64
}

// Claims are the only record of current obligations. A release changes availability
// without editing the original assessment or maintaining a second balance.
func (b *Book) Exposure(id string) (Exposure, string) {
	p := b.Policies[id]
	if p == nil {
		return Exposure{}, "missing"
	}
	var x Exposure
	for _, claim := range b.Claims {
		if claim.Policy == id {
			x.Reserved += claim.Reserved
			x.Paid += claim.Paid
		}
	}
	x.Available = p.Limit - x.Reserved - x.Paid
	return x, ""
}

func (b *Book) Close(id string) string {
	p := b.Policies[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "expired" {
		return "conflict"
	}
	if b.Today <= p.End+30 {
		return "early"
	}
	for _, claim := range b.Claims {
		if claim.Policy == id && claim.Status != "settled" && claim.Status != "denied" && claim.Status != "withdrawn" {
			return "pending"
		}
	}
	p.Status = "closed"
	return ""
}

type Statement struct {
	Claims, Denied     int
	Paid, Unused, Loss int64
}

func (b *Book) Statement(id string) (Statement, string) {
	p := b.Policies[id]
	if p == nil {
		return Statement{}, "missing"
	}
	if p.Status != "closed" {
		return Statement{}, "conflict"
	}
	var total Statement
	for _, claim := range b.Claims {
		if claim.Policy != id {
			continue
		}
		total.Claims++
		if claim.Status == "denied" {
			total.Denied++
		}
		total.Paid += claim.Paid
		total.Loss += claim.Finding.Cost + claim.Finding.Loss
	}
	total.Unused = p.Limit - total.Paid
	return total, ""
}
