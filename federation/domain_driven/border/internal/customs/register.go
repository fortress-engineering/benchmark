package customs

type importer struct {
	Unit, Company, Broker, Status string
}

func (a *importer) license(grant bool) string {
	if a == nil {
		return "missing"
	}
	if grant == (a.Status == "licensed") {
		return "conflict"
	}
	if grant {
		a.Status = "licensed"
	} else {
		a.Status = "suspended"
	}
	return ""
}

type surety struct {
	Importer                string
	Limit, Expiry, Exposure int
}

func (s *surety) covers(importer string, today int) string {
	if s == nil {
		return "missing"
	}
	if s.Importer != importer {
		return "mismatch"
	}
	if s.Expiry < today {
		return "expired"
	}
	return ""
}

func (s *surety) reserve(tax int) string {
	if tax > s.Limit-s.Exposure {
		return "limit"
	}
	s.Exposure += tax
	return ""
}

func (s *surety) release(tax int) {
	if tax > s.Exposure {
		panic("inconsistent surety exposure")
	}
	s.Exposure -= tax
}

type payment struct {
	Declaration, Wire string
	Amount            int
	Actor             string
}

type office struct {
	Today        int
	Importers    map[string]*importer
	Tariffs      tariffBook
	Bonds        map[string]*surety
	Declarations map[string]*declaration
	Payments     map[string]payment
}

func openOffice() office {
	return office{Today: 1, Importers: map[string]*importer{}, Tariffs: tariffBook{Schedules: map[string]schedule{}, Bans: map[string]bool{}}, Bonds: map[string]*surety{}, Declarations: map[string]*declaration{}, Payments: map[string]payment{}}
}

func positive(n int) bool { return n >= 1 && n <= 1000000 }

func (o *office) advance(day int) string {
	if day <= o.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	o.Today = day
	return ""
}

func (o office) register(id, unit, broker string, directory unitDirectory) string {
	if o.Importers[id] != nil {
		return "duplicate"
	}
	record, err := directory.lookup(unit)
	if err != "" {
		return err
	}
	if !record.active {
		return "conflict"
	}
	o.Importers[id] = &importer{Unit: unit, Company: record.company, Broker: broker, Status: "licensed"}
	return ""
}

func (o office) licensed(id string) string {
	a := o.Importers[id]
	if a == nil {
		return "missing"
	}
	if a.Status != "licensed" {
		return "conflict"
	}
	return ""
}

func (o office) underwrite(id, account string, limit, expiry int) string {
	if o.Bonds[id] != nil {
		return "duplicate"
	}
	if err := o.licensed(account); err != "" {
		return err
	}
	if !positive(limit) || expiry < o.Today || expiry > 365000 {
		return "invalid"
	}
	o.Bonds[id] = &surety{Importer: account, Limit: limit, Expiry: expiry}
	return ""
}

func (o office) manifest(id, account, site, origin, actor string) string {
	if o.Declarations[id] != nil {
		return "duplicate"
	}
	if err := o.licensed(account); err != "" {
		return err
	}
	if o.Importers[account].Broker != actor {
		return "denied"
	}
	o.Declarations[id] = &declaration{ID: id, Importer: account, Site: site, Origin: origin, Status: "draft", Items: map[string]*item{}}
	return ""
}

// Items and deliveries have global identifiers but belong to the declaring
// aggregate. Resolve ownership here without persisting a second copy.
func (o office) findItem(id string) (*declaration, *item) {
	for _, d := range o.Declarations {
		if i := d.Items[id]; i != nil {
			return d, i
		}
	}
	return nil, nil
}

func (o office) findDelivery(id string) (*declaration, *item, *delivery) {
	for _, d := range o.Declarations {
		for _, i := range d.Items {
			if r := i.Deliveries[id]; r != nil {
				return d, i, r
			}
		}
	}
	return nil, nil, nil
}

func (o office) file(id, key string) string {
	d := o.Declarations[id]
	if err := d.require("draft"); err != "" {
		return err
	}
	if err := o.licensed(d.Importer); err != "" {
		return err
	}
	s := o.Bonds[key]
	if err := s.covers(d.Importer, o.Today); err != "" {
		return err
	}
	return d.file(key, s, o.Tariffs, o.Today)
}

func (o office) remit(id string, p payment, treasury clearingHouse) string {
	if _, exists := o.Payments[id]; exists {
		return "duplicate"
	}
	d := o.Declarations[p.Declaration]
	if err := d.require("examined"); err != "" {
		return err
	}
	if !positive(p.Amount) || p.Amount > d.balance() {
		return "invalid"
	}
	for _, other := range o.Payments {
		if other.Wire == p.Wire {
			return "duplicate"
		}
	}
	transfer, err := treasury.transfer(p.Wire)
	if err != "" {
		return err
	}
	if !transfer.final {
		return "waiting"
	}
	if transfer.principal != p.Amount || transfer.maker != p.Actor {
		return "mismatch"
	}
	d.Paid += p.Amount
	o.Payments[id] = p
	return ""
}
