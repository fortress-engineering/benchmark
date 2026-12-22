package capital

const lastMonth = 1200

// Offset is total elapsed life at the last reassessment. The opening
// basis is fixed for the segment, even across reversals.
type Segment struct{ Base, Offset, Length int }

func (p *Part) depreciation(elapsed int) int {
	s := p.Segment
	n := elapsed - s.Offset
	basis := s.Base - p.Residual
	return basis*(n+1)/s.Length - basis*n/s.Length
}

type Entry struct{ Opening, Charge, Closing int }

func (r *Register) Charge(id string) string {
	p := r.Parts[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "service" {
		return "conflict"
	}
	if _, ok := p.Entries[r.Month]; ok {
		return "conflict"
	}
	if p.Pending != "" {
		return "pending"
	}
	charge := p.depreciation(p.Elapsed)
	p.Entries[r.Month] = Entry{p.Book, charge, p.Book - charge}
	p.Book -= charge
	p.Accumulated += charge
	p.Elapsed++
	if p.Elapsed == p.Life {
		p.Status = "mature"
	}
	return "ok"
}

func (r *Register) Detail(id string, month int) (Entry, string) {
	p := r.Parts[id]
	if p == nil {
		return Entry{}, "missing"
	}
	if month < 1 || month > lastMonth {
		return Entry{}, "invalid"
	}
	e, ok := p.Entries[month]
	if !ok {
		return Entry{}, "missing"
	}
	return e, "ok"
}

func (r *Register) Undo(id, actor string) string {
	p := r.Parts[id]
	if p == nil {
		return "missing"
	}
	if !p.inUse() {
		return "conflict"
	}
	e, ok := p.Entries[r.Month]
	if !ok {
		return "missing"
	}
	if r.Assets[p.Asset].Controller != actor {
		return "denied"
	}
	delete(p.Entries, r.Month)
	p.Book = e.Opening
	p.Accumulated -= e.Charge
	p.Elapsed--
	p.Status = "service"
	return "ok"
}

func (r *Register) Schedule(id string) (map[int]int, string) {
	p := r.Parts[id]
	if p == nil {
		return nil, "missing"
	}
	if !p.inUse() {
		return nil, "conflict"
	}
	month := r.Month
	if _, posted := p.Entries[month]; posted {
		month++
	}
	result := make(map[int]int)
	for n := p.Elapsed; n < p.Life && month <= lastMonth; n++ {
		result[month] = p.depreciation(n)
		month++
	}
	return result, "ok"
}

type Statement struct{ Month, Gross, Expense, Loss, Carrying, Gain int }

func (r *Register) Close(id string) string {
	if r.Seals[id] != nil {
		return "duplicate"
	}
	s := &Statement{Month: r.Month}
	for _, a := range r.Assessments {
		if a.Status == "proposed" {
			return "pending"
		}
		if a.Month == r.Month {
			s.Loss += a.Loss
		}
	}
	for _, p := range r.Parts {
		e, posted := p.Entries[r.Month]
		if p.Status == "service" && !posted {
			return "incomplete"
		}
		if p.inUse() {
			s.Gross += p.Cost
			s.Carrying += p.Book
		}
		s.Expense += e.Charge
		if p.Sale != nil && p.Sale.Month == r.Month {
			s.Gain += p.Sale.Gain
		}
	}
	if r.Month >= lastMonth {
		return "limit"
	}
	r.Seals[id] = s
	r.Month++
	return "ok"
}
