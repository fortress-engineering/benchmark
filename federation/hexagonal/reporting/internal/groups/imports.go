package groups

type Import struct {
	Member, Agreement, Line              string
	Delta, Converted, Owned              int64
	Status, Source, Counterparty, Signer string
}

func rounded(value, factor int64) int64 {
	if value < 0 {
		return -((-value*factor + 5000) / 10000)
	}
	return (value*factor + 5000) / 10000
}

func (r *Register) Gather(id string, feed BookFeed) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "collecting" {
		return "conflict"
	}
	byBook := map[string]string{}
	for member, m := range p.Perimeter {
		if m.Rate == 0 {
			return "rate"
		}
		byBook[m.Book] = member
	}
	movements, failure := feed.Movements(p.Cut)
	if failure != "" {
		return failure
	}
	imports := map[string]*Import{}
	for key, v := range movements {
		member, covered := byBook[v.Book]
		if !covered {
			continue
		}
		if v.Delta < -1000000 || v.Delta > 1000000 {
			return "invalid"
		}
		m := p.Perimeter[member]
		converted := rounded(v.Delta, m.Rate)
		imports[key] = &Import{Member: member, Agreement: v.Agreement, Line: v.Line,
			Delta: v.Delta, Converted: converted, Owned: rounded(converted, m.Share), Status: "pending"}
	}
	p.Imports = imports
	p.Status = "gathered"
	return ""
}

func (r *Register) gathered(id, entry string) (*Pack, *Import, string) {
	p := r.Packs[id]
	if p == nil {
		return nil, nil, "missing"
	}
	if p.Status != "gathered" {
		return nil, nil, "conflict"
	}
	item := p.Imports[entry]
	if item == nil {
		return nil, nil, "missing"
	}
	return p, item, ""
}

func (r *Register) Classify(id, entry string, feed BookFeed) string {
	_, item, failure := r.gathered(id, entry)
	if failure != "" {
		return failure
	}
	if item.Status != "pending" {
		return "duplicate"
	}
	kind, key, failure := feed.Origin(item.Agreement)
	if failure != "" {
		return failure
	}
	item.Source = key
	item.Status = "external"
	if kind == "transfer" {
		item.Status = "internal"
	}
	return ""
}

func (r *Register) Match(id, entry, member, actor string, amount int64) string {
	p, item, failure := r.gathered(id, entry)
	if failure != "" {
		return failure
	}
	if item.Status != "internal" {
		return "conflict"
	}
	other := p.Perimeter[member]
	if other == nil {
		return "missing"
	}
	if p.Perimeter[item.Member].Company == other.Company {
		return "domestic"
	}
	if actor == p.Preparer || actor == r.Groups[p.Group].Officer {
		return "separation"
	}
	if amount != item.Converted {
		return "mismatch"
	}
	item.Status = "matched"
	item.Counterparty = member
	item.Signer = actor
	return ""
}

func (r *Register) Contest(id, entry string) string {
	_, item, failure := r.gathered(id, entry)
	if failure != "" {
		return failure
	}
	if item.Status != "matched" {
		return "conflict"
	}
	item.Status = "disputed"
	return ""
}

func (r *Register) Resolve(id, entry, actor string) string {
	p, item, failure := r.gathered(id, entry)
	if failure != "" {
		return failure
	}
	if item.Status != "disputed" {
		return "conflict"
	}
	if actor != r.Groups[p.Group].Officer {
		return "denied"
	}
	item.Status = "matched"
	return ""
}
