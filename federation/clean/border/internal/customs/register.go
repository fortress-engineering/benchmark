package customs

import "network/group/border/internal/customs/model"

type Register struct {
	Today        int
	Importers    map[string]*model.Importer
	Tariffs      model.Tariffs
	Banned       map[string]bool
	Bonds        map[string]*model.Bond
	Declarations map[string]*model.Declaration
	Items        map[string]*model.Item
	Payments     map[string]*model.Payment
	Deliveries   map[string]*model.Delivery
}

func New() *Register {
	return &Register{
		Today: 1, Importers: make(map[string]*model.Importer), Tariffs: make(model.Tariffs),
		Banned: make(map[string]bool), Bonds: make(map[string]*model.Bond),
		Declarations: make(map[string]*model.Declaration), Items: make(map[string]*model.Item),
		Payments: make(map[string]*model.Payment), Deliveries: make(map[string]*model.Delivery),
	}
}

type Unit struct{ Company, Status string }
type Wire struct {
	Status, Maker string
	Principal     int
}

type Partners interface {
	Unit(id string) (Unit, string)
	Wire(id string) (Wire, string)
	SignClearance(id, mandate, unit, actor string, items int) string
	Receive(id, site, sku string, units int) string
}

type Office struct {
	*Register
	Partners Partners
}

func (o Office) Advance(day int) string {
	if day <= o.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	o.Today = day
	return ""
}

func (o Office) Enroll(id, ref, broker string) string {
	if o.Importers[id] != nil {
		return "duplicate"
	}
	unit, err := o.Partners.Unit(ref)
	if err != "" {
		return err
	}
	if unit.Status != "active" {
		return "conflict"
	}
	o.Importers[id] = &model.Importer{Unit: ref, Company: unit.Company, Broker: broker, Status: "licensed"}
	return ""
}

func (o Office) Suspend(id string) string {
	i := o.Importers[id]
	if err := i.Licensed(); err != "" {
		return err
	}
	i.Status = "suspended"
	return ""
}
func (o Office) License(id string) string {
	i := o.Importers[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "suspended" {
		return "conflict"
	}
	i.Status = "licensed"
	return ""
}

func (o Office) Tariff(id string, s model.Schedule) string { return o.Tariffs.Add(id, s, o.Today) }

func (o Office) SetBan(origin string, banned bool) string {
	if o.Banned[origin] == banned {
		return "conflict"
	}
	o.Banned[origin] = banned
	return ""
}

func (o Office) Quote(sku, origin string, value int) (model.Assessment, string) {
	return o.Tariffs.Assess(sku, origin, value, o.Today, o.Banned[origin])
}

func (o Office) Bond(id, ref string, limit, expiry int) string {
	if o.Bonds[id] != nil {
		return "duplicate"
	}
	if err := o.Importers[ref].Licensed(); err != "" {
		return err
	}
	if limit <= 0 || limit > 1000000 || expiry < o.Today || expiry > 365000 {
		return "invalid"
	}
	o.Bonds[id] = &model.Bond{Importer: ref, Limit: limit, Expiry: expiry}
	return ""
}
