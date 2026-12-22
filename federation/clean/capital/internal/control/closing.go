package control

import "network/group/capital/internal/matching"

func (o Office) Propose(id, actor string) string {
	if o.Closes[id] != nil {
		return "duplicate"
	}
	if o.Pending != "" {
		return "pending"
	}
	report, fail := o.Summarize(actor)
	if fail != "" {
		return fail
	}
	o.Closes[id], o.Pending = report, id
	return ""
}

func (o Office) Abandon(id, actor string) string {
	report := o.Closes[id]
	if report == nil {
		return "missing"
	}
	if report.Status != "proposed" {
		return "conflict"
	}
	if actor != report.Preparer {
		return "denied"
	}
	report.Status, o.Pending = "abandoned", ""
	return ""
}

func (o Office) Seal(id, actor, mandate, site string) string {
	report := o.Closes[id]
	if report == nil {
		return "missing"
	}
	if report.Status != "proposed" {
		return "conflict"
	}
	if actor == report.Preparer {
		return "separation"
	}
	for _, s := range o.Statements {
		if s.Period == report.Period && actor == s.Reconciler {
			return "separation"
		}
	}
	if fail := o.Peers.SignAudit(id, actor, mandate, site, report.Statements); fail != "" {
		return fail
	}
	report.Status, o.Pending = "sealed", ""
	o.Period++
	return ""
}

func (o Office) History(id string) (map[string]matching.Evidence, string) {
	report := o.Closes[id]
	if report == nil {
		return nil, "missing"
	}
	if report.Status != "sealed" {
		return nil, "conflict"
	}
	rows := map[string]matching.Evidence{}
	for key, proof := range o.Proofs {
		if o.Statements[proof.Statement].Period == report.Period {
			rows[key] = *proof
		}
	}
	return rows, ""
}
