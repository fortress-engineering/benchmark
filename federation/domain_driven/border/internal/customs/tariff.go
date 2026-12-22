package customs

type schedule struct {
	ID, SKU, Origin          string
	DutyRate, VATRate, Start int
}

type assessment struct {
	Schedule  string
	Duty, VAT int
}

func (a assessment) tax() int { return a.Duty + a.VAT }

type tariffBook struct {
	Schedules map[string]schedule
	Bans      map[string]bool
}

func (b tariffBook) publish(s schedule, today int) string {
	if _, exists := b.Schedules[s.ID]; exists {
		return "duplicate"
	}
	if s.DutyRate < 0 || s.DutyRate > 10000 || s.VATRate < 0 || s.VATRate > 10000 || s.Start < today || s.Start > 365000 {
		return "invalid"
	}
	for _, existing := range b.Schedules {
		if existing.SKU == s.SKU && existing.Origin == s.Origin && existing.Start == s.Start {
			return "duplicate"
		}
	}
	b.Schedules[s.ID] = s
	return ""
}

func (b tariffBook) prohibit(origin string, banned bool) string {
	if b.Bans[origin] == banned {
		return "conflict"
	}
	if banned {
		b.Bans[origin] = true
	} else {
		delete(b.Bans, origin)
	}
	return ""
}

func (b tariffBook) quote(sku, origin string, value, today int) (assessment, string) {
	if b.Bans[origin] {
		return assessment{}, "embargo"
	}
	if !positive(value) {
		return assessment{}, "invalid"
	}
	var tariff schedule
	for _, s := range b.Schedules {
		if s.SKU == sku && s.Origin == origin && s.Start <= today && s.Start > tariff.Start {
			tariff = s
		}
	}
	if tariff.Start == 0 {
		return assessment{}, "missing"
	}
	duty := (value*tariff.DutyRate + 5000) / 10000
	vat := ((value+duty)*tariff.VATRate + 5000) / 10000
	return assessment{tariff.ID, duty, vat}, ""
}
