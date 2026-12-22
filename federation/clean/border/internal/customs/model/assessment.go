package model

type Schedule struct {
	SKU, Origin          string
	Rate, VATRate, Start int
}

type Tariffs map[string]Schedule

func (t Tariffs) Add(id string, s Schedule, today int) string {
	if _, ok := t[id]; ok {
		return "duplicate"
	}
	if s.Rate < 0 || s.Rate > 10000 || s.VATRate < 0 || s.VATRate > 10000 || s.Start < today || s.Start > 365000 {
		return "invalid"
	}
	for _, prior := range t {
		if prior.SKU == s.SKU && prior.Origin == s.Origin && prior.Start == s.Start {
			return "duplicate"
		}
	}
	t[id] = s
	return ""
}

type Assessment struct {
	Schedule  string
	Duty, VAT int
}

func (a Assessment) Total() int { return a.Duty + a.VAT }

func (t Tariffs) Assess(sku, origin string, value, today int, banned bool) (Assessment, string) {
	if banned {
		return Assessment{}, "embargo"
	}
	if value < 1 || value > 1000000 {
		return Assessment{}, "invalid"
	}
	var chosen Schedule
	var key string
	for id, s := range t {
		if s.SKU == sku && s.Origin == origin && s.Start <= today && s.Start > chosen.Start {
			key, chosen = id, s
		}
	}
	if key == "" {
		return Assessment{}, "missing"
	}
	duty := (value*chosen.Rate + 5000) / 10000
	vat := ((value+duty)*chosen.VATRate + 5000) / 10000
	return Assessment{key, duty, vat}, ""
}

type Bond struct {
	Importer                string
	Limit, Expiry, Exposure int
}

func (b *Bond) Eligible(importer string, today int) string {
	if b == nil {
		return "missing"
	}
	if b.Importer != importer {
		return "mismatch"
	}
	if b.Expiry < today {
		return "expired"
	}
	return ""
}

func (b *Bond) Reserve(tax int) string {
	if b.Limit-b.Exposure < tax {
		return "limit"
	}
	b.Exposure += tax
	return ""
}
