package filing

type Sources interface {
	Payroll(key string) (Run, string)
	Customs(key string) (Declaration, string)
	Control(key string) (Register, string)
	Factor(key string) (Exposure, string)
}

type Run struct {
	Company, Status string
	Week            int
	Gross, Withheld int64
}

type Declaration struct {
	Status             string
	Duty, VAT, Penalty int64
}

type Register struct {
	Status             string
	Period             int
	Gross, Corrections int64
}

type Exposure struct {
	PrincipalDue, FeeDue, ObservedPaid, WrittenOff int64
}

type Item struct {
	Return, Kind, Key, Status string
	A, B                      int64
}

const maxValue = 1_000_000_000_000

func (b Book) Include(id, ref, kind, key string, sources Sources) string {
	if b.Items[id] != nil {
		return "duplicate"
	}
	r := b.Returns[ref]
	if r == nil {
		return "missing"
	}
	if r.Status != "draft" {
		return "conflict"
	}
	for _, item := range b.Items {
		if item.Return == ref && item.Kind == kind && item.Key == key && item.Status == "included" {
			return "duplicate"
		}
	}
	i := &Item{Return: ref, Kind: kind, Key: key, Status: "included"}
	switch kind {
	case "wages":
		run, failure := sources.Payroll(key)
		if failure != "" {
			return failure
		}
		if run.Status != "closed" {
			return "waiting"
		}
		if run.Company != b.Senders[r.Sender].Company || run.Week != r.Period {
			return "mismatch"
		}
		i.A, i.B = run.Gross, run.Withheld
	case "imports":
		d, failure := sources.Customs(key)
		if failure != "" {
			return failure
		}
		if d.Status != "closed" {
			return "waiting"
		}
		if d.Duty < 0 || d.VAT < 0 || d.Duty > maxValue-d.VAT {
			return "invalid"
		}
		i.A, i.B = d.Duty+d.VAT, d.Penalty
	case "clearing":
		entry, failure := sources.Control(key)
		if failure != "" {
			return failure
		}
		if entry.Status != "sealed" {
			return "waiting"
		}
		if entry.Period != r.Period {
			return "mismatch"
		}
		i.A, i.B = entry.Gross, entry.Corrections
	case "credit":
		e, failure := sources.Factor(key)
		if failure != "" {
			return failure
		}
		if e.PrincipalDue != 0 || e.FeeDue != 0 {
			return "waiting"
		}
		i.A, i.B = e.ObservedPaid, e.WrittenOff
	default:
		return "invalid"
	}
	if i.A < 0 || i.B < 0 || i.A > maxValue || i.B > maxValue {
		return "invalid"
	}
	if r.Protocol == 1 && (i.A > 999_999_999 || i.B > 999_999_999 || kind == "credit") {
		return "upgrade"
	}
	b.Items[id] = i
	return ""
}

func (b Book) Remove(id string) string {
	i := b.Items[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "included" || b.Returns[i.Return].Status != "draft" {
		return "conflict"
	}
	i.Status = "removed"
	return ""
}

type Amounts struct {
	Count int
	A, B  int64
}

func (b Book) Totals(id string) map[string]Amounts {
	if b.Returns[id] == nil {
		return nil
	}
	totals := map[string]Amounts{}
	for _, i := range b.Items {
		if i.Return != id || i.Status != "included" {
			continue
		}
		t := totals[i.Kind]
		t.Count++
		t.A += i.A
		t.B += i.B
		totals[i.Kind] = t
	}
	return totals
}

func (b Book) Delta(id string) (map[string]Amounts, string) {
	r := b.Returns[id]
	if r == nil {
		return nil, "missing"
	}
	if r.Parent == "" || (r.Status != "accepted" && r.Status != "superseded") {
		return nil, "conflict"
	}
	change := b.Totals(id)
	for kind, p := range b.Totals(r.Parent) {
		t := change[kind]
		t.Count -= p.Count
		t.A -= p.A
		t.B -= p.B
		change[kind] = t
	}
	return change, ""
}
