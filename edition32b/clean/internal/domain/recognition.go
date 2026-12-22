package domain

type Recognition struct {
	Kind, Reference string
	Value           int
}

type SourceFact struct {
	Kind, Status string
	Amount       int
}

func (s Recognition) Namespace() string {
	switch s.Kind {
	case "payout", "refund":
		return "payment"
	case "build", "service", "sale":
		return s.Kind
	default:
		return ""
	}
}

func (j *Journal) Recognize(source Recognition, fact SourceFact) Fault {
	if source.Namespace() == "payment" {
		if fact.Kind != source.Kind {
			return "mismatch"
		}
		if fact.Status != "settled" && fact.Status != "reversed" {
			return Waiting
		}
	}
	debits := 0
	for _, n := range j.Preview() {
		if n > 0 {
			debits += n
		}
	}
	if debits != fact.Amount {
		return "mismatch"
	}
	source.Value = debits
	j.Source = source
	return ""
}
