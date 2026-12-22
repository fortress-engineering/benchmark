package model

type Importer struct{ Unit, Company, Broker, Status string }

func (i *Importer) Licensed() string {
	if i == nil {
		return "missing"
	}
	if i.Status != "licensed" {
		return "conflict"
	}
	return ""
}

type Declaration struct {
	Importer, Site, Origin, Status, Bond, Inspector string
	Duty, VAT, Paid, Penalty                        int
}

func (d *Declaration) Require(status string) string {
	if d == nil {
		return "missing"
	}
	if d.Status != status {
		return "conflict"
	}
	return ""
}

func (d *Declaration) Tax() int         { return d.Duty + d.VAT }
func (d *Declaration) Outstanding() int { return d.Tax() + d.Penalty - d.Paid }

func (d *Declaration) Inspect(actor, broker, kind string, amount int) string {
	if actor == broker {
		return "separation"
	}
	switch kind {
	case "clear":
		if amount != 0 {
			return "invalid"
		}
		d.Status = "examined"
	case "hold":
		if amount <= 0 || amount > 1000000 {
			return "invalid"
		}
		d.Status = "held"
	default:
		return "invalid"
	}
	d.Penalty, d.Inspector = amount, actor
	return ""
}

func (d *Declaration) Independent(actor, broker string) bool {
	return actor != broker && actor != d.Inspector
}

func (d *Declaration) Decide(actor, broker string, penalty int) string {
	if !d.Independent(actor, broker) {
		return "separation"
	}
	if penalty < 0 || penalty > d.Penalty {
		return "invalid"
	}
	d.Penalty, d.Status = penalty, "examined"
	return ""
}

type Payment struct {
	Declaration, Wire string
	Amount            int
	Actor             string
}

type Item struct {
	Declaration, SKU, Status string
	Units, Value             int
	Assessment
	Released, Reserved int
}

func (i *Item) Reserve(units int) string {
	if i == nil {
		return "missing"
	}
	if i.Status != "free" {
		return "conflict"
	}
	if units <= 0 || units > 1000000 {
		return "invalid"
	}
	if units > i.Units-i.Released-i.Reserved {
		return "shortage"
	}
	i.Reserved += units
	return ""
}

func (i *Item) Stock(units int) {
	i.Reserved -= units
	i.Released += units
	if i.Released == i.Units {
		i.Status = "stocked"
	}
}

type Delivery struct {
	Item   string
	Units  int
	Status string
}

func (d *Delivery) Require(state string) string {
	if d == nil {
		return "missing"
	}
	if d.Status != state {
		return "conflict"
	}
	return ""
}
