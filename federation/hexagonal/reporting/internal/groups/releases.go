package groups

type Total struct{ Exposure, Attributable, Eliminated, Reported int64 }

func (r *Register) Submit(id string) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "gathered" {
		return "conflict"
	}
	totals := map[string]Total{}
	for _, m := range p.Perimeter {
		totals[m.Company] = Total{}
	}
	for _, item := range p.Imports {
		if item.Status != "external" && item.Status != "matched" {
			return "incomplete"
		}
		company := p.Perimeter[item.Member].Company
		t := totals[company]
		t.Exposure += item.Converted
		t.Attributable += item.Owned
		if item.Status == "matched" {
			t.Eliminated += item.Owned
		}
		t.Reported = t.Attributable - t.Eliminated
		totals[company] = t
	}
	p.Totals = totals
	p.Status = "submitted"
	return ""
}

func (r *Register) Report(id string) (map[string]Total, string) {
	p := r.Packs[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Status != "submitted" && p.Status != "signed" && p.Status != "released" {
		return nil, "conflict"
	}
	return p.Totals, ""
}

func (r *Register) Certify(id, mandate, actor string, attestation Attestation) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "submitted" {
		return "conflict"
	}
	if actor != r.Groups[p.Group].Officer {
		return "denied"
	}
	first := ""
	for key := range p.Perimeter {
		if first == "" || key < first {
			first = key
		}
	}
	if failure := attestation.SignAudit(id, mandate, p.Perimeter[first].Unit, actor, max(1, len(p.Imports))); failure != "" {
		return failure
	}
	p.Status = "signed"
	return ""
}

func (r *Register) Release(id string, day int) string {
	p := r.Packs[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "signed" {
		return "conflict"
	}
	if day < 1 || day > 365000 {
		return "invalid"
	}
	g := r.Groups[p.Group]
	if n := len(g.Releases); n > 0 && r.Packs[g.Releases[n-1]].ReleasedDay >= day {
		return "stale"
	}
	g.Releases = append(g.Releases, id)
	p.Number = len(g.Releases)
	p.ReleasedDay = day
	p.Status = "released"
	return ""
}

func (r *Register) Variance(id, ref string) (map[string]int64, string) {
	current := r.Packs[id]
	if current == nil {
		return nil, "missing"
	}
	if current.Status != "released" {
		return nil, "conflict"
	}
	prior := r.Packs[ref]
	if prior == nil {
		return nil, "missing"
	}
	if prior.Status != "released" {
		return nil, "conflict"
	}
	if prior.Group != current.Group {
		return nil, "mismatch"
	}
	if prior.Number >= current.Number {
		return nil, "stale"
	}
	diff := map[string]int64{}
	for company, t := range current.Totals {
		diff[company] = t.Reported
	}
	for company, t := range prior.Totals {
		diff[company] -= t.Reported
	}
	return diff, ""
}
